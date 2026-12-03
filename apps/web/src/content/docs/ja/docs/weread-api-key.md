---
title: WeRead API キーの取得
description: Web ブラウザまたはスマホアプリから公式 WeRead Skill 認証情報を発行し、Yomitomo で安全に連携・接続テストを行います。
---

WeRead（微信読書）のノート同期は、公式の WeRead Skill API を利用しています。専用の API キーを発行し、Yomitomo の「設定 > データソース > WeRead」に登録することで、ローカルへの安全な増量同期が可能になります。

## 取得方法 1：Web ブラウザから取得

1. PC ブラウザで <a href="https://weread.qq.com/r/weread-skills" target="_blank" rel="noopener noreferrer">WeRead Skill 公式管理ページ</a>を開きます。
2. 画面中央の「快速配置（クイック設定）」をクリックします。
3. QR コード等をスキャンして WeRead アカウントにログインします。
4. 「获取 API Key（API キーの取得）」エリアで新規作成するか、既存のキーをコピーします。
5. Yomitomo に戻り、「設定 > データソース > WeRead」にキーを貼り付けて「保存」をクリックします。

<picture>
  <img
    src="/assets/weread-api-key-web-quick-config.webp"
    alt="WeRead Skill 公式サイトのクイック設定画面"
    width="1800"
    height="1359"
    loading="eager"
    decoding="async"
  />
</picture>

<picture>
  <img
    src="/assets/weread-api-key-web-created.webp"
    alt="WeRead Skill 公式サイトで API キーが発行された状態"
    width="1800"
    height="1385"
    loading="lazy"
    decoding="async"
  />
</picture>

## 取得方法 2：スマホアプリから取得

1. スマホで「微信読書（WeRead）」アプリを開き、ログイン状態を確認します。
2. 画面右下の「我（マイページ）」タブをタップします。
3. 画面右上のメニュー/歯車アイコンをタップして設定画面を開きます。
4. 設定一覧をスクロールし、「微信読書 Skill」をタップします。
5. ページ内の「获取 API Key」項目までスクロールします。
6. API キーを生成またはコピーします。
7. Yomitomo に戻り、「設定 > データソース > WeRead」にキーを貼り付けて「保存」します。

<picture>
  <img
    src="/assets/weread-api-key-app-me-tab.webp"
    alt="WeRead アプリのマイページ画面"
    width="720"
    height="1566"
    loading="lazy"
    decoding="async"
  />
</picture>

<picture>
  <img
    src="/assets/weread-api-key-app-skill-entry.webp"
    alt="WeRead アプリ設定内の Skill メニュー項目"
    width="720"
    height="1566"
    loading="lazy"
    decoding="async"
  />
</picture>

<picture>
  <img
    src="/assets/weread-api-key-app-created.webp"
    alt="WeRead アプリで API キーが発行された画面"
    width="720"
    height="1566"
    loading="lazy"
    decoding="async"
  />
</picture>

## 接続テストと同期の実行

「設定 > データソース > WeRead」で API キーを保存後、「接続テスト」をクリックして正常に疎通できることを確認します。成功後、ライブラリ画面の「WeRead を同期」をクリックすれば、書籍、ハイライト、思考メモがローカルライブラリへ取り込まれます。同じ設定画面で「Yomitomo でウェブ版を開く」を選ぶと、アプリ内からハイライト箇所へ移動したり読書したりすることもできます。

## 入口が見つからない・接続に失敗する場合

| 症状 | 確認ポイント |
| --- | --- |
| アプリに「微信読書 Skill」が見当たらない | まず上記の公式 Web ページを利用し、スマホアプリが最新版か確認してください。提供状況は公式ページの案内に準じます。 |
| 保存後に認証エラーになる | キー全体が余分な空白なしでコピーされているか確認してください。キーをリセットした場合は、新しい値を再保存してください。 |
| 接続は成功するのに期待したメモが出ない | キーを発行した WeRead アカウントを確認し、WeRead 側に元のハイライトや考えがあるか確認してください。 |
| タイムアウトや回数制限になる | ブラウザで公式ページを開けるか確認し、時間をおいて再試行してください。連続して同期を繰り返さないでください。 |

API キーはアカウントの認証情報です。公開スクリーンショットや不具合報告に含めないでください。Yomitomo は公式インターフェースを使用しますが、外部 API の長期的な提供継続やアカウント制限が発生しないことを保証するものではありません。

## キー取得後にできること

同期結果の確認、Markdown エクスポート、バックアップ範囲については[WeRead ノート同期ガイド](/ja/blog/scenarios/weread-migration/)をご覧ください。

<a href="/ja/#download" data-umami-event="download_section_click" data-umami-event-language="ja" data-umami-event-placement="guide">Yomitomo をダウンロードして WeRead のハイライトと考えをローカルに保存する</a>。
