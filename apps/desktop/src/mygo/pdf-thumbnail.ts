import { createPdfiumEngine } from '@embedpdf/engines/pdfium-worker-engine';
import devPdfiumWasmUrl from '@embedpdf/pdfium/pdfium.wasm?url';
import { pdfiumFontFallback } from '../renderer/src/source/pdfium/app-source-bookcase-pdfium-open-trace';

let engine: ReturnType<typeof createPdfiumEngine> | undefined;
let queue: Promise<ArrayBuffer | null> = Promise.resolve(null);

// Queue the file reads too, so a shelf of new books only holds one full PDF at a time.
export async function renderPdfThumbnail(readFile: () => Promise<ArrayBuffer>) {
  const job = queue.then(async () => {
    const content = await readFile();
    const wasmUrl = import.meta.env.DEV ? devPdfiumWasmUrl : '/pdfium/pdfium.wasm';
    const pdfium = (engine ??= createPdfiumEngine(new URL(wasmUrl, location.href).href, {
      fontFallback: pdfiumFontFallback,
    }));
    const doc = await pdfium.openDocumentBuffer({ id: 'thumbnail', content }).toPromise();
    try {
      const page = doc.pages[0];
      if (!page) return null;
      const { width, height } = page.size;
      const scaleFactor = Math.min(300 / width, 600 / height, 2);
      if (!(width > 0 && height > 0 && scaleFactor >= 0.01)) return null;
      const blob = await pdfium
        .renderPage(doc, page, { scaleFactor, imageType: 'image/jpeg', imageQuality: 0.72 })
        .toPromise();
      return blob.arrayBuffer();
    } finally {
      await pdfium.closeDocument(doc).toPromise();
    }
  });
  const settled = job.catch(() => null);
  queue = settled;
  const result = await settled;
  if (queue === settled && engine) {
    void engine
      .destroy()
      .toPromise()
      .catch(() => {});
    engine = undefined;
  }
  return result;
}
