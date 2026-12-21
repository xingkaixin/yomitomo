import { describe, expect, it } from 'vitest';
import { createPdfTextAnchor, type TextAnchor } from '@yomitomo/shared';
import type { DesktopIpcInvokeArgs } from './ipc-contract';
import { validateDesktopIpcStreamRequest } from './ipc-event-schemas';
import { validateDesktopIpcInvokeArgs } from './ipc-schemas';

describe('desktop IPC argument schemas', () => {
  const pdfAnchor = createPdfTextAnchor({
    pageText: 'Reading memory connects saved judgments',
    pageIndex: 0,
    start: 0,
    end: 39,
    pageWidth: 600,
    pageHeight: 400,
    rects: [{ x: 0.03, y: 0.18, width: 0.7, height: 0.05 }],
  });

  it('preserves PDF location fields when validating annotation writes', () => {
    const args = annotationArgs(pdfAnchor);

    expect(validateDesktopIpcInvokeArgs('article:save-annotation', args)).toEqual(args);
  });

  it('keeps ordinary text anchor parsing and EPUB locations unchanged', () => {
    const anchor = {
      exact: 'Reading memory',
      prefix: '',
      suffix: '',
      start: 0,
      end: 14,
      chapterId: 'chapter_1',
      textStartInBook: 20,
      textEndInBook: 34,
    };
    const untrustedAnchor = { ...anchor, injected: true };
    const args = annotationArgs(untrustedAnchor);

    expect(validateDesktopIpcInvokeArgs('article:save-annotation', args)).toEqual(
      annotationArgs(anchor),
    );
  });

  it('returns parsed arguments without unknown object fields', () => {
    const args = [
      {
        soundEffectsEnabled: true,
        selectionActionShortcuts: {
          copy: 'mod+c',
          readerChat: 'Alt+Q',
          annotate: '',
          injected: 'nested',
        },
        injected: 'root',
      },
    ] as unknown as DesktopIpcInvokeArgs<'settings:save'>;

    expect(validateDesktopIpcInvokeArgs('settings:save', args)).toEqual([
      {
        soundEffectsEnabled: true,
        selectionActionShortcuts: { copy: 'mod+c', readerChat: 'Alt+Q', annotate: '' },
      },
    ]);
  });

  it('accepts inline image avatars when saving a discussion comment', () => {
    const avatar = `data:image/svg+xml,${encodeURIComponent(
      `<svg xmlns="http://www.w3.org/2000/svg"><desc>${'A'.repeat(5000)}</desc></svg>`,
    )}`;
    const args: DesktopIpcInvokeArgs<'article:save-comment'> = [
      {
        articleId: 'article_1',
        annotationId: 'annotation_1',
        comment: {
          id: 'comment_1',
          author: {
            kind: 'user',
            userId: 'user_1',
            username: 'reader',
            avatar,
          },
          content: 'A saved thought',
          createdAt: '2026-08-25T03:49:12.000Z',
        },
      },
    ];

    expect(validateDesktopIpcInvokeArgs('article:save-comment', args)).toEqual(args);
  });

  it('rejects non-finite numbers across migrated IPC numeric fields', () => {
    const nonFiniteValues = [Number.NaN, Number.POSITIVE_INFINITY, Number.NEGATIVE_INFINITY];
    const validRect = { x: 10, y: 20, width: 300, height: 200 };

    expect(validateDesktopIpcInvokeArgs('agent:save', [{ temperature: 0.7 }])).toEqual([
      { temperature: 0.7 },
    ]);
    expect(
      validateDesktopIpcInvokeArgs('annotation-discussion:open', [
        { articleId: 'article_1', annotationId: 'annotation_1', sourceRect: validRect },
      ]),
    ).toEqual([{ articleId: 'article_1', annotationId: 'annotation_1', sourceRect: validRect }]);
    expect(
      validateDesktopIpcInvokeArgs('weread:set-reader-bounds', [{ ...validRect, compact: false }]),
    ).toEqual([{ ...validRect, compact: false }]);
    expect(
      validateDesktopIpcStreamRequest(
        'agent:distillation-review:stream',
        distillationStreamRequest(0.7),
      ).success,
    ).toBe(true);

    for (const invalidNumber of nonFiniteValues) {
      expect(() =>
        validateDesktopIpcInvokeArgs('agent:save', [{ temperature: invalidNumber }]),
      ).toThrow();

      for (const field of ['x', 'y', 'width', 'height'] as const) {
        expect(() =>
          validateDesktopIpcInvokeArgs('annotation-discussion:open', [
            {
              articleId: 'article_1',
              annotationId: 'annotation_1',
              sourceRect: { ...validRect, [field]: invalidNumber },
            },
          ]),
        ).toThrow();

        expect(() =>
          validateDesktopIpcInvokeArgs('weread:set-reader-bounds', [
            { ...validRect, compact: false, [field]: invalidNumber },
          ]),
        ).toThrow();
      }

      expect(
        validateDesktopIpcStreamRequest(
          'agent:distillation-review:stream',
          distillationStreamRequest(invalidNumber),
        ).success,
      ).toBe(false);
    }
  });

  it('rejects unknown keys on both article:reader-chat-state union branches', () => {
    const selectionPayload: DesktopIpcInvokeArgs<'article:reader-chat-state'> = [
      {
        articleId: 'article_1',
        selectedAssistantId: 'assistant_1',
        initialSessionId: 'session_1',
      },
    ];
    const statePayload: DesktopIpcInvokeArgs<'article:reader-chat-state'> = [
      {
        articleId: 'article_1',
        readerChatState: undefined,
      },
    ];

    expect(validateDesktopIpcInvokeArgs('article:reader-chat-state', selectionPayload)).toEqual(
      selectionPayload,
    );
    expect(validateDesktopIpcInvokeArgs('article:reader-chat-state', statePayload)).toEqual(
      statePayload,
    );

    expect(() =>
      validateDesktopIpcInvokeArgs('article:reader-chat-state', [
        { ...selectionPayload[0], unknownKey: true },
      ] as unknown as DesktopIpcInvokeArgs<'article:reader-chat-state'>),
    ).toThrow();

    expect(() =>
      validateDesktopIpcInvokeArgs('article:reader-chat-state', [
        { ...statePayload[0], unknownKey: true },
      ] as unknown as DesktopIpcInvokeArgs<'article:reader-chat-state'>),
    ).toThrow();
  });
});

function annotationArgs(anchor: TextAnchor): DesktopIpcInvokeArgs<'article:save-annotation'> {
  return [
    {
      articleId: 'pdf_fixture',
      annotation: {
        id: 'annotation_fixture',
        anchor,
        author: { kind: 'user', username: 'reader' },
        color: '#f4c95d',
        comments: [],
        createdAt: '2026-08-30T04:00:00.000Z',
        updatedAt: '2026-08-30T04:00:00.000Z',
      },
    },
  ];
}

function distillationStreamRequest(temperature: number) {
  return {
    requestId: 'req_1',
    payload: {
      agentUsername: 'reviewer',
      agentRoster: [
        {
          id: 'agent_1',
          kind: 'review' as const,
          enabled: true,
          nickname: 'Reviewer',
          username: 'reviewer',
          avatar: 'R',
          annotationColor: '#f4c95d',
          annotationDensity: 'medium' as const,
          temperature,
          personalityName: 'Critical',
        },
      ],
      article: {
        title: 'Test Article',
        url: 'https://example.com/article',
        text: 'Reading memory connects saved judgments',
      },
      annotation: {
        id: 'annotation_1',
        anchor: {
          exact: 'Reading memory',
          prefix: '',
          suffix: '',
          start: 0,
          end: 14,
        },
        author: { kind: 'user' as const, username: 'reader' },
        color: '#f4c95d',
        comments: [],
        createdAt: '2026-08-30T04:00:00.000Z',
        updatedAt: '2026-08-30T04:00:00.000Z',
      },
      userComment: {
        id: 'comment_1',
        author: { kind: 'user' as const, username: 'reader' },
        content: 'Please review this draft',
        createdAt: '2026-08-30T04:00:00.000Z',
      },
    },
  };
}
