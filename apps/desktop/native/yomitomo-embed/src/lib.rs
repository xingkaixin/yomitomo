use std::ffi::{CStr, c_char};
use std::path::Path;
use std::ptr;
use std::slice;
use std::sync::OnceLock;

use ort::session::Session;
use ort::value::Tensor;
use tokenizers::{EncodeOptions, Tokenizer, TruncationDirection, TruncationParams};

const EMBED_DIM: usize = 768;

static ORT_INIT: OnceLock<Result<(), String>> = OnceLock::new();

pub struct EmbedHandle {
    tokenizer: Tokenizer,
    session: Session,
}

fn write_err(buf: *mut c_char, cap: usize, msg: &str) {
    if buf.is_null() || cap == 0 {
        return;
    }
    let bytes = msg.as_bytes();
    let n = bytes.len().min(cap.saturating_sub(1));
    unsafe {
        ptr::copy_nonoverlapping(bytes.as_ptr(), buf as *mut u8, n);
        *buf.add(n) = 0;
    }
}

fn init_ort_once(ort_lib_path: &str) -> Result<(), String> {
    ORT_INIT
        .get_or_init(|| {
            ort::init_from(ort_lib_path)
                .map_err(|e| format!("ort::init_from failed: {e}"))?
                .with_name("yomitomo-embed")
                .commit();
            Ok(())
        })
        .clone()
}

fn build_session(onnx_path: &Path, threads: usize) -> Result<Session, String> {
    let builder = Session::builder().map_err(|e| e.to_string())?;
    let builder = builder.with_intra_threads(threads).map_err(|e| e.to_string())?;
    let mut builder = builder.with_inter_threads(1).map_err(|e| e.to_string())?;
    builder.commit_from_file(onnx_path).map_err(|e| e.to_string())
}

#[unsafe(no_mangle)]
pub extern "C" fn yomitomo_embed_open(
    model_dir: *const c_char,
    ort_lib_path: *const c_char,
    intra_threads: i32,
    err_buf: *mut c_char,
    err_cap: usize,
) -> *mut EmbedHandle {
    if model_dir.is_null() || ort_lib_path.is_null() {
        write_err(err_buf, err_cap, "null path argument");
        return ptr::null_mut();
    }
    let dir_str = match unsafe { CStr::from_ptr(model_dir) }.to_str() {
        Ok(s) => s,
        Err(e) => {
            write_err(err_buf, err_cap, &format!("invalid model_dir UTF-8: {e}"));
            return ptr::null_mut();
        }
    };
    let ort_str = match unsafe { CStr::from_ptr(ort_lib_path) }.to_str() {
        Ok(s) => s,
        Err(e) => {
            write_err(err_buf, err_cap, &format!("invalid ort_lib_path UTF-8: {e}"));
            return ptr::null_mut();
        }
    };

    if let Err(e) = init_ort_once(ort_str) {
        write_err(err_buf, err_cap, &e);
        return ptr::null_mut();
    }

    let base = Path::new(dir_str);
    let tok_path = base.join("tokenizer.json");
    let onnx_path = base.join("onnx").join("model_q4.onnx");

    let tokenizer = match tokenizers::from_file(&tok_path) {
        Ok(t) => t,
        Err(e) => {
            write_err(err_buf, err_cap, &format!("load tokenizer.json: {e}"));
            return ptr::null_mut();
        }
    };

    let threads = intra_threads.clamp(1, 8) as usize;
    let session = match build_session(&onnx_path, threads) {
        Ok(s) => s,
        Err(e) => {
            write_err(err_buf, err_cap, &format!("load onnx/model_q4.onnx: {e}"));
            return ptr::null_mut();
        }
    };

    Box::into_raw(Box::new(EmbedHandle { tokenizer, session }))
}

#[unsafe(no_mangle)]
pub extern "C" fn yomitomo_embed_encode(
    handle: *mut EmbedHandle,
    text: *const c_char,
    max_tokens: i32,
    out_vec: *mut f32,
    err_buf: *mut c_char,
    err_cap: usize,
) -> i32 {
    if handle.is_null() || text.is_null() || out_vec.is_null() {
        write_err(err_buf, err_cap, "null encode argument");
        return -1;
    }
    let st = unsafe { &mut *handle };
    let input_str = match unsafe { CStr::from_ptr(text) }.to_str() {
        Ok(s) => s,
        Err(e) => {
            write_err(err_buf, err_cap, &format!("invalid text UTF-8: {e}"));
            return -2;
        }
    };

    let limit = max_tokens.clamp(16, 4096) as usize;
    let opts = EncodeOptions::default()
        .with_truncation(TruncationParams::new(limit).with_direction(TruncationDirection::Right));

    let encs = match st.tokenizer.encode(input_str, &opts).wait() {
        Ok(v) => v,
        Err(e) => {
            write_err(err_buf, err_cap, &format!("tokenize failed: {e}"));
            return -3;
        }
    };
    let enc = match encs.into_iter().next() {
        Some(e) => e,
        None => {
            write_err(err_buf, err_cap, "missing encoding");
            return -3;
        }
    };

    let ids: Vec<i64> = enc.ids().iter().map(|&id| id as i64).collect();
    let seq_len = ids.len();
    if seq_len == 0 {
        write_err(err_buf, err_cap, "empty token sequence");
        return -4;
    }
    let mask: Vec<i64> = match enc.attention_mask() {
        Some(slice) if slice.len() == seq_len => slice.iter().map(|&m| m as i64).collect(),
        _ => vec![1i64; seq_len],
    };

    let input_ids = match Tensor::from_array(([1usize, seq_len], ids)) {
        Ok(t) => t,
        Err(e) => {
            write_err(err_buf, err_cap, &format!("input_ids tensor: {e}"));
            return -5;
        }
    };
    let attention_mask = match Tensor::from_array(([1usize, seq_len], mask)) {
        Ok(t) => t,
        Err(e) => {
            write_err(err_buf, err_cap, &format!("attention_mask tensor: {e}"));
            return -6;
        }
    };

    let outputs = match st
        .session
        .run(ort::inputs!["input_ids" => input_ids, "attention_mask" => attention_mask])
    {
        Ok(o) => o,
        Err(e) => {
            write_err(err_buf, err_cap, &format!("onnx run failed: {e}"));
            return -7;
        }
    };

    let emb_ref = if let Some(v) = outputs.get("sentence_embedding") {
        v
    } else if outputs.len() > 0 {
        &outputs[0]
    } else {
        write_err(err_buf, err_cap, "missing sentence_embedding output");
        return -8;
    };

    let (_shape, data) = match emb_ref.try_extract_tensor::<f32>() {
        Ok(pair) => pair,
        Err(e) => {
            write_err(err_buf, err_cap, &format!("extract f32 tensor: {e}"));
            return -9;
        }
    };
    if data.len() < EMBED_DIM {
        write_err(err_buf, err_cap, &format!("unexpected embedding dim: {}", data.len()));
        return -10;
    }

    // L2-normalize the 768-dim sentence embedding.
    let mut norm_sq: f64 = 0.0;
    for &v in &data[..EMBED_DIM] {
        norm_sq += (v as f64) * (v as f64);
    }
    let norm = norm_sq.sqrt().max(1e-12);
    let out_slice = unsafe { slice::from_raw_parts_mut(out_vec, EMBED_DIM) };
    for i in 0..EMBED_DIM {
        out_slice[i] = ((data[i] as f64) / norm) as f32;
    }
    0
}

#[unsafe(no_mangle)]
pub extern "C" fn yomitomo_embed_close(handle: *mut EmbedHandle) {
    if !handle.is_null() {
        unsafe {
            drop(Box::from_raw(handle));
        }
    }
}
