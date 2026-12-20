/**
 * /admin/instagram — the "From the print room" strip on the home page.
 *
 * Each post is a cover image plus the link to the reel or post it opens.
 * Position decides the order (smallest first); hide a post without deleting it
 * by unticking Show on the home page. The page can hold twelve.
 */

'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import { Button, Input } from '@/components/ui';
import {
  createInstagramPost,
  deleteInstagramPost,
  listInstagramPosts,
  updateInstagramPost,
} from '@/lib/admin-api';
import {
  Checkbox,
  ConfirmButton,
  EmptyPanel,
  ErrorPanel,
  ImageUploadButton,
  LoadingRows,
  Notice,
  PageHeader,
  Panel,
} from '@/components/admin';
import type { AdminInstagramPost } from '@/types/admin';
import type { ApiErrorBody } from '@/types';

const MAX_POSTS = 12;

interface Draft {
  imageUrl: string;
  linkUrl: string;
  caption: string;
  position: string;
  isActive: boolean;
}

function draftOf(post: AdminInstagramPost): Draft {
  return {
    imageUrl: post.imageUrl,
    linkUrl: post.linkUrl,
    caption: post.caption ?? '',
    position: String(post.position),
    isActive: post.isActive,
  };
}

const EMPTY: Draft = { imageUrl: '', linkUrl: '', caption: '', position: '', isActive: true };

function toInt(value: string): number | null {
  const text = value.trim();
  if (text === '' || !/^\d+$/.test(text)) return null;
  return Number.parseInt(text, 10);
}

/** First field-level message the server sent, else its general one. */
function messageOf(error: ApiErrorBody): string {
  const first = error.fields ? Object.values(error.fields)[0] : undefined;
  return first ?? error.message;
}

export default function AdminInstagramPage() {
  const [rows, setRows] = useState<AdminInstagramPost[] | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);

  const [drafts, setDrafts] = useState<Record<string, Draft>>({});
  const [busyId, setBusyId] = useState<string | null>(null);
  const [rowError, setRowError] = useState<{ id: string; message: string } | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [fresh, setFresh] = useState<Draft>(EMPTY);
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    void (async () => {
      const result = await listInstagramPosts();
      if (cancelled) return;
      setLoading(false);
      if (result.ok) {
        setRows(result.data);
        setDrafts(Object.fromEntries(result.data.map((p) => [p.id, draftOf(p)])));
      } else {
        setRows(null);
        setError(result.error);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [attempt]);

  const ordered = useMemo(
    () => [...(rows ?? [])].sort((a, b) => a.position - b.position),
    [rows],
  );

  function patchDraft(id: string, patch: Partial<Draft>) {
    setDrafts((prev) => {
      const current = prev[id];
      return current ? { ...prev, [id]: { ...current, ...patch } } : prev;
    });
  }

  async function save(post: AdminInstagramPost) {
    const draft = drafts[post.id];
    if (!draft) return;
    const position = toInt(draft.position);
    if (position === null) {
      setRowError({ id: post.id, message: 'Position is a whole number, 0 or more.' });
      return;
    }
    setBusyId(post.id);
    setRowError(null);
    setNotice(null);
    const result = await updateInstagramPost(post.id, {
      imageUrl: draft.imageUrl.trim(),
      linkUrl: draft.linkUrl.trim(),
      caption: draft.caption.trim(),
      position,
      isActive: draft.isActive,
    });
    setBusyId(null);
    if (result.ok) {
      setRows((prev) => (prev ?? []).map((r) => (r.id === post.id ? result.data : r)));
      setDrafts((prev) => ({ ...prev, [post.id]: draftOf(result.data) }));
      setNotice('Saved. The home page shows it within a few minutes.');
      return;
    }
    setRowError({ id: post.id, message: messageOf(result.error) });
  }

  async function remove(post: AdminInstagramPost) {
    setBusyId(post.id);
    setRowError(null);
    setNotice(null);
    const result = await deleteInstagramPost(post.id);
    setBusyId(null);
    if (result.ok) {
      setRows((prev) => (prev ?? []).filter((r) => r.id !== post.id));
      setNotice('Removed from the home page.');
      return;
    }
    setRowError({ id: post.id, message: messageOf(result.error) });
  }

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setCreating(true);
    setCreateError(null);
    setNotice(null);
    const position = toInt(fresh.position);
    const result = await createInstagramPost({
      imageUrl: fresh.imageUrl.trim(),
      linkUrl: fresh.linkUrl.trim(),
      caption: fresh.caption.trim(),
      // Blank means "at the end": the server picks the next free position.
      ...(position === null ? {} : { position }),
      isActive: fresh.isActive,
    });
    setCreating(false);
    if (result.ok) {
      setRows((prev) => [...(prev ?? []), result.data]);
      setDrafts((prev) => ({ ...prev, [result.data.id]: draftOf(result.data) }));
      setFresh(EMPTY);
      setNotice('Added. The home page shows it within a few minutes.');
      return;
    }
    setCreateError(messageOf(result.error));
  }

  const full = (rows?.length ?? 0) >= MAX_POSTS;

  return (
    <>
      <PageHeader
        title="Instagram"
        subtitle="The row of posts on the home page. Each one is a cover picture that opens a reel or post."
      />

      {notice ? (
        <div className="mb-4">
          <Notice tone="ok">{notice}</Notice>
        </div>
      ) : null}

      <Panel title="Add a post" className="mb-4">
        <form onSubmit={create} noValidate className="flex flex-col gap-3">
          {createError ? <Notice tone="bad">{createError}</Notice> : null}
          {full ? (
            <Notice tone="warn">
              The strip holds {MAX_POSTS} posts. Delete one to make room.
            </Notice>
          ) : null}

          <Input
            id="ig-new-link"
            label="Link to the reel or post"
            placeholder="https://www.instagram.com/reel/…"
            value={fresh.linkUrl}
            hint="Open the reel on Instagram, tap Share, then Copy link."
            onChange={(e) => setFresh({ ...fresh, linkUrl: e.target.value })}
          />

          <div className="flex flex-col gap-2">
            <Input
              id="ig-new-image"
              label="Cover image"
              placeholder="Upload below, or paste an https:// address"
              value={fresh.imageUrl}
              onChange={(e) => setFresh({ ...fresh, imageUrl: e.target.value })}
            />
            <ImageUploadButton
              purpose="social"
              label="Upload cover"
              remindToSave="Now press Add post."
              onUploaded={(image) => setFresh((f) => ({ ...f, imageUrl: image.url }))}
            />
            {fresh.imageUrl ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img
                src={fresh.imageUrl}
                alt="Cover preview"
                className="h-32 w-auto rounded border border-line object-cover"
              />
            ) : null}
          </div>

          <div className="grid gap-3 sm:grid-cols-[1fr_8rem]">
            <Input
              id="ig-new-caption"
              label="Caption (screen readers and tooltips)"
              placeholder="The Suzuka circuit poster"
              value={fresh.caption}
              onChange={(e) => setFresh({ ...fresh, caption: e.target.value })}
            />
            <Input
              id="ig-new-position"
              label="Position"
              inputMode="numeric"
              placeholder="End"
              hint="Blank puts it last."
              value={fresh.position}
              onChange={(e) => setFresh({ ...fresh, position: e.target.value })}
            />
          </div>

          <div>
            <Button type="submit" variant="primary" disabled={creating || full}>
              {creating ? 'Adding…' : 'Add post'}
            </Button>
          </div>
        </form>
      </Panel>

      {loading ? (
        <LoadingRows rows={3} />
      ) : error ? (
        <ErrorPanel error={error} what="load Instagram posts" onRetry={retry} />
      ) : ordered.length === 0 ? (
        <EmptyPanel
          title="Nothing on the strip yet"
          body="Add a post above. Until there is one, the home page leaves this section out."
        />
      ) : (
        <ul className="flex flex-col gap-3">
          {ordered.map((post) => {
            const draft = drafts[post.id] ?? draftOf(post);
            const failed = rowError?.id === post.id ? rowError.message : null;
            return (
              <li key={post.id}>
                <Panel>
                  <div className="grid gap-4 sm:grid-cols-[7rem_1fr]">
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img
                      src={draft.imageUrl}
                      alt=""
                      className="aspect-[4/5] w-28 rounded border border-line object-cover"
                    />
                    <div className="flex flex-col gap-3">
                      <Input
                        id={`ig-link-${post.id}`}
                        label="Link"
                        value={draft.linkUrl}
                        onChange={(e) => patchDraft(post.id, { linkUrl: e.target.value })}
                      />
                      <Input
                        id={`ig-image-${post.id}`}
                        label="Cover image"
                        value={draft.imageUrl}
                        onChange={(e) => patchDraft(post.id, { imageUrl: e.target.value })}
                      />
                      <ImageUploadButton
                        purpose="social"
                        label="Replace cover"
                        remindToSave="Now press Save."
                        onUploaded={(image) => patchDraft(post.id, { imageUrl: image.url })}
                      />
                      <div className="grid gap-3 sm:grid-cols-[1fr_8rem]">
                        <Input
                          id={`ig-caption-${post.id}`}
                          label="Caption"
                          value={draft.caption}
                          onChange={(e) => patchDraft(post.id, { caption: e.target.value })}
                        />
                        <Input
                          id={`ig-position-${post.id}`}
                          label="Position"
                          inputMode="numeric"
                          value={draft.position}
                          onChange={(e) => patchDraft(post.id, { position: e.target.value })}
                        />
                      </div>
                    </div>
                  </div>

                  <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
                    <Checkbox
                      id={`ig-active-${post.id}`}
                      label="Show on the home page"
                      checked={draft.isActive}
                      onChange={(next) => patchDraft(post.id, { isActive: next })}
                    />
                    <div className="flex flex-wrap items-center gap-2">
                      <Button
                        variant="ghost"
                        disabled={busyId === post.id}
                        onClick={() => void save(post)}
                      >
                        {busyId === post.id ? 'Saving…' : 'Save'}
                      </Button>
                      <ConfirmButton
                        label="Delete"
                        confirmLabel="Delete it"
                        question="Remove this post?"
                        variant="quiet"
                        disabled={busyId === post.id}
                        onConfirm={() => void remove(post)}
                      />
                    </div>
                  </div>
                  {failed ? (
                    <div className="mt-3">
                      <Notice tone="bad">{failed}</Notice>
                    </div>
                  ) : null}
                </Panel>
              </li>
            );
          })}
        </ul>
      )}
    </>
  );
}
