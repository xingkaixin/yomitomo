import { changelogsUrl, englishChangelogsUrl, japaneseChangelogsUrl } from '../../site-links';
export type Lang = 'zh-CN' | 'en' | 'ja';
const copy = {
  'zh-CN': {
    nav: { docs: '文档', blog: '博客', changelogs: '更新日志', download: '下载', label: '主导航' },
    hero: {
      ctaMac: '下载 macOS 版',
      ctaWin: '下载 Windows 版',
      mobileCopy: '发送链接到电脑',
      mobileCopied: '已复制，去电脑打开',
      mobileGithub: '在 GitHub 收藏',
    },
    companions: {
      'reading-partner': {
        name: '林知微',
        role: '页边同读者',
        say: '读到这里我也停了一下。作者说的“判断”，是不是比“结论”更早，也更不确定？',
      },
      'question-mentor': {
        name: '许问渠',
        role: '追问导师',
        say: '你上一次因为一句话改变看法，是什么时候？那句话现在还找得到吗？',
      },
      'insight-editor': {
        name: '陈砚书',
        role: '洞见整理员',
        say: '这句话把阅读的产出从“内容”换成了“判断”。可以记成：停下来的地方，才是读过的证据。',
      },
      'root-reviewer': {
        name: '周砚',
        role: '根因审读者',
        say: '作者默认判断比内容更持久，但全文没有给证据。如果当时的判断错了，留下它的价值在哪里？',
      },
      'concept-translator': {
        name: '沈清源',
        role: '概念翻译员',
        say: '这里的“判断”更接近读者当时的立场，不是对错评价。就像你在页边写下的那句“我不同意”。',
      },
      'structure-navigator': {
        name: '顾行简',
        role: '结构领航员',
        say: '这句是第二段的收束。前面铺垫“读完什么都没留下”，后一段转向笔记软件的局限。',
      },
    },
    columns: [
      {
        title: '产品功能',
        links: [
          { label: '阅读库与合集', href: '/docs/library/' },
          { label: '阅读器与锚定批注', href: '/docs/reader/' },
          { label: 'AI 伴读助手', href: '/docs/ai-companions/' },
          { label: '讨论沉淀', href: '/docs/sedimentation/' },
        ],
      },
      {
        title: '阅读场景',
        links: [
          { label: '微信读书 API Key', href: '/docs/weread-api-key/' },
          { label: '微信读书同步', href: '/blog/scenarios/weread-migration/' },
          { label: 'Ollama 本地模型', href: '/blog/scenarios/local-ai-reading-with-ollama/' },
          { label: 'Readwise 替代对比', href: '/blog/scenarios/readwise-reader-alternative/' },
          { label: '学术论文精读', href: '/blog/scenarios/academic-paper-reading/' },
          { label: '本地隐私边界', href: '/blog/scenarios/local-first-privacy/' },
        ],
      },
    ],
  },
  en: {
    nav: {
      docs: 'Docs',
      blog: 'Blog',
      changelogs: 'Release Notes',
      download: 'Download',
      label: 'Main navigation',
    },
    hero: {
      ctaMac: 'Download for macOS',
      ctaWin: 'Download for Windows',
      mobileCopy: 'Send link to desktop',
      mobileCopied: 'Copied — open on desktop',
      mobileGithub: 'Star on GitHub',
    },
    companions: {
      'reading-partner': {
        name: 'June Hartley',
        role: 'Margin Reading Companion',
        say: 'I paused here too. Does the author\'s "judgment" come earlier than a conclusion, and with less certainty?',
      },
      'question-mentor': {
        name: 'Maya Brooks',
        role: 'Question Mentor',
        say: 'When did a sentence last change your mind? Can you still find that sentence?',
      },
      'insight-editor': {
        name: 'Marcus Reed',
        role: 'Insight Editor',
        say: 'This moves the output of reading from content to judgment. You could note it as: where you stopped is the evidence that you read.',
      },
      'root-reviewer': {
        name: 'Gideon Frost',
        role: 'First-Principles Reviewer',
        say: 'The author assumes judgment outlasts content, but offers no evidence. If that judgment was wrong, what is the value of keeping it?',
      },
      'concept-translator': {
        name: 'Iris Chen',
        role: 'Concept Translator',
        say: '"Judgment" here is closer to where the reader stood at the time, not a verdict. Like the "I disagree" you wrote in the margin.',
      },
      'structure-navigator': {
        name: 'Daniel Park',
        role: 'Structure Navigator',
        say: 'This closes the second paragraph. It builds on "nothing left after reading" and turns to the limits of note apps.',
      },
    },
    columns: [
      {
        title: 'Product',
        links: [
          { label: 'Library & Collections', href: '/en/docs/library/' },
          { label: 'Reader & Anchored Notes', href: '/en/docs/reader/' },
          { label: 'AI Companions', href: '/en/docs/ai-companions/' },
          { label: 'Distillation', href: '/en/docs/sedimentation/' },
        ],
      },
      {
        title: 'Workflows',
        links: [
          {
            label: 'Readwise Reader Alternative',
            href: '/en/blog/scenarios/readwise-reader-alternative/',
          },
          {
            label: 'Ollama Local Models',
            href: '/en/blog/scenarios/local-ai-reading-with-ollama/',
          },
          { label: 'Zotero AI PDF Workflow', href: '/en/blog/scenarios/zotero-academic-workflow/' },
          { label: 'PDF Annotation', href: '/en/blog/scenarios/pdf-annotation/' },
          { label: 'Local-First Privacy', href: '/en/blog/scenarios/local-first-privacy/' },
        ],
      },
    ],
  },
  ja: {
    nav: {
      docs: 'ドキュメント',
      blog: 'ブログ',
      changelogs: '更新履歴',
      download: 'ダウンロード',
      label: 'メインナビゲーション',
    },
    hero: {
      ctaMac: 'macOS版をダウンロード',
      ctaWin: 'Windows版をダウンロード',
      mobileCopy: 'PCへリンクを送る',
      mobileCopied: 'コピーしました（PCで開く）',
      mobileGithub: 'GitHubでスター',
    },
    companions: {
      'reading-partner': {
        name: '高橋 葵',
        role: '余白の読書伴走者',
        say: '私もここで立ち止まりました。著者の言う「判断」は、「結論」より早く、より不確かなものではないでしょうか。',
      },
      'question-mentor': {
        name: '水野 花',
        role: '問いの案内人',
        say: '一文で考えが変わったのは、最後にいつでしたか。その一文は今も見つかりますか。',
      },
      'insight-editor': {
        name: '橘 駿',
        role: '洞察の編集者',
        say: 'この一文は、読書の成果を「内容」から「判断」へ置き換えています。「立ち止まった場所こそ、読んだ証拠」と記録できます。',
      },
      'root-reviewer': {
        name: '黒沢 蓮',
        role: '前提を問う批評者',
        say: '著者は判断のほうが内容より長く残ると決めていますが、根拠を示していません。その判断が誤りなら、残す価値はどこにありますか。',
      },
      'concept-translator': {
        name: '白川 澪',
        role: '概念の翻訳者',
        say: 'ここでの「判断」は正誤の評価ではなく、読者のそのときの立場に近い言葉です。余白に書いた「同意できない」のようなものです。',
      },
      'structure-navigator': {
        name: '森 海斗',
        role: '構成ナビゲーター',
        say: 'この一文は第二段落の結びです。「読み終えて何も残らない」を受け、次の段落でメモアプリの限界へ移ります。',
      },
    },
    columns: [
      {
        title: '機能',
        links: [
          { label: 'ライブラリ', href: '/ja/docs/library/' },
          { label: 'リーダーと原文注釈', href: '/ja/docs/reader/' },
          { label: 'AI読書パートナー', href: '/ja/docs/ai-companions/' },
          { label: '対話とまとめ', href: '/ja/docs/sedimentation/' },
        ],
      },
      {
        title: '活用シーン',
        links: [
          { label: 'Zotero AI 論文精読', href: '/ja/blog/scenarios/zotero-academic-workflow/' },
          { label: 'Ollama ローカルAI', href: '/ja/blog/scenarios/local-ai-reading-with-ollama/' },
          {
            label: 'Readwise Reader 代替',
            href: '/ja/blog/scenarios/readwise-reader-alternative/',
          },
          { label: 'PDF精読と注釈', href: '/ja/blog/scenarios/pdf-annotation/' },
          { label: 'ローカルプライバシー', href: '/ja/blog/scenarios/local-first-privacy/' },
        ],
      },
    ],
  },
};
export function getHomeCopy(lang: Lang) {
  const t = (zh: string, en: string, ja: string) => (lang === 'en' ? en : lang === 'ja' ? ja : zh);
  const prefix = t('', '/en', '/ja');
  const { nav } = copy[lang];
  const resources = [
    { label: nav.docs, href: prefix + '/docs/' },
    { label: nav.blog, href: prefix + '/blog/' },
    { label: nav.changelogs, href: prefix + '/changelogs/' },
  ];
  return {
    ...copy[lang],
    t,
    prefix,
    resources,
    latestRelease: t(changelogsUrl, englishChangelogsUrl, japaneseChangelogsUrl),
  };
}
