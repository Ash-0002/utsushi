/**
 * /admin/categories — small CRUD with explicit position ordering.
 *
 * Delete is refused with 409 while live products still reference a category,
 * which is the right answer: reassign the products first.
 */

'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import { Button, Input } from '@/components/ui';
import {
  createCategory,
  deleteCategory,
  listCategories,
  updateCategory,
} from '@/lib/admin-api';
import {
  Checkbox,
  ConfirmButton,
  EmptyPanel,
  ErrorPanel,
  LoadingRows,
  Notice,
  PageHeader,
  Panel,
  Textarea,
  slugify,
} from '@/components/admin';
import type { ApiErrorBody, Category } from '@/types';

interface Draft {
  name: string;
  slug: string;
  description: string;
  position: string;
  isActive: boolean;
}

function draftOf(category: Category): Draft {
  return {
    name: category.name,
    slug: category.slug,
    description: category.description ?? '',
    position: String(category.position ?? 0),
    isActive: category.isActive,
  };
}

function toInt(value: string): number | null {
  const text = value.trim();
  if (text === '' || !/^-?\d+$/.test(text)) return null;
  return Number.parseInt(text, 10);
}

export default function AdminCategoriesPage() {
  const [rows, setRows] = useState<Category[] | null>(null);
  const [error, setError] = useState<ApiErrorBody | null>(null);
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);

  const [drafts, setDrafts] = useState<Record<string, Draft>>({});
  const [busyId, setBusyId] = useState<string | null>(null);
  const [rowError, setRowError] = useState<{ id: string; error: ApiErrorBody } | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [newName, setNewName] = useState('');
  const [newSlug, setNewSlug] = useState('');
  const [newSlugTouched, setNewSlugTouched] = useState(false);
  const [newPosition, setNewPosition] = useState('0');
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<ApiErrorBody | null>(null);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    void (async () => {
      const result = await listCategories();
      if (cancelled) return;
      setLoading(false);
      if (result.ok) {
        setRows(result.data);
        setDrafts(
          Object.fromEntries(result.data.map((category) => [category.id, draftOf(category)])),
        );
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
    () => [...(rows ?? [])].sort((a, b) => a.position - b.position || a.name.localeCompare(b.name)),
    [rows],
  );

  function patchDraft(id: string, patch: Partial<Draft>) {
    setDrafts((prev) => {
      const current = prev[id];
      if (!current) return prev;
      return { ...prev, [id]: { ...current, ...patch } };
    });
  }

  async function save(category: Category) {
    const draft = drafts[category.id];
    if (!draft) return;
    const position = toInt(draft.position);
    if (draft.name.trim().length < 2 || position === null) {
      setRowError({
        id: category.id,
        error: { code: 'VALIDATION_FAILED', message: 'A name and a whole-number position.' },
      });
      return;
    }
    setBusyId(category.id);
    setRowError(null);
    setNotice(null);
    const result = await updateCategory(category.id, {
      name: draft.name.trim(),
      slug: draft.slug.trim(),
      description: draft.description.trim(),
      position,
      isActive: draft.isActive,
    });
    setBusyId(null);
    if (result.ok) {
      setRows((prev) =>
        (prev ?? []).map((row) => (row.id === category.id ? result.data : row)),
      );
      setNotice(`Saved ${draft.name.trim()}.`);
      return;
    }
    setRowError({ id: category.id, error: result.error });
  }

  async function remove(category: Category) {
    setBusyId(category.id);
    setRowError(null);
    setNotice(null);
    const result = await deleteCategory(category.id);
    setBusyId(null);
    if (result.ok) {
      setRows((prev) => (prev ?? []).filter((row) => row.id !== category.id));
      setNotice(`Deleted ${category.name}.`);
      return;
    }
    setRowError({ id: category.id, error: result.error });
  }

  async function create(e: React.FormEvent) {
    e.preventDefault();
    const position = toInt(newPosition);
    if (newName.trim().length < 2 || position === null) {
      setCreateError({
        code: 'VALIDATION_FAILED',
        message: 'A name of at least two characters and a whole-number position.',
      });
      return;
    }
    setCreating(true);
    setCreateError(null);
    const result = await createCategory({
      name: newName.trim(),
      slug: (newSlug.trim() || slugify(newName)).trim(),
      description: '',
      position,
      isActive: true,
    });
    setCreating(false);
    if (result.ok) {
      setRows((prev) => [...(prev ?? []), result.data]);
      setDrafts((prev) => ({ ...prev, [result.data.id]: draftOf(result.data) }));
      setNewName('');
      setNewSlug('');
      setNewSlugTouched(false);
      setNotice(`Added ${result.data.name}.`);
      return;
    }
    setCreateError(result.error);
  }

  return (
    <>
      <PageHeader title="Categories" subtitle="Position decides the order on the storefront." />

      {notice ? (
        <div className="mb-4">
          <Notice tone="ok">{notice}</Notice>
        </div>
      ) : null}

      <Panel title="Add a category" className="mb-4">
        <form onSubmit={create} noValidate className="flex flex-col gap-3">
          {createError ? <Notice tone="bad">{createError.message}</Notice> : null}
          <div className="grid gap-3 sm:grid-cols-3">
            <Input
              id="cat-new-name"
              label="Name"
              value={newName}
              onChange={(e) => {
                const value = e.target.value;
                setNewName(value);
                if (!newSlugTouched) setNewSlug(slugify(value));
              }}
            />
            <Input
              id="cat-new-slug"
              label="Slug"
              value={newSlug}
              hint="Fills itself from the name."
              onChange={(e) => {
                setNewSlugTouched(true);
                setNewSlug(e.target.value);
              }}
            />
            <Input
              id="cat-new-position"
              label="Position"
              inputMode="numeric"
              value={newPosition}
              onChange={(e) => setNewPosition(e.target.value)}
            />
          </div>
          <div>
            <Button type="submit" variant="primary" disabled={creating}>
              {creating ? 'Adding…' : 'Add category'}
            </Button>
          </div>
        </form>
      </Panel>

      {loading ? (
        <LoadingRows rows={4} />
      ) : error ? (
        <ErrorPanel error={error} what="load categories" onRetry={retry} />
      ) : ordered.length === 0 ? (
        <EmptyPanel
          title="No categories"
          body="Add one above. Products can sit without a category, but the shop filter needs them."
        />
      ) : (
        <ul className="flex flex-col gap-3">
          {ordered.map((category) => {
            const draft = drafts[category.id] ?? draftOf(category);
            const failed = rowError?.id === category.id ? rowError.error : null;
            return (
              <li key={category.id}>
                <Panel>
                  <div className="grid gap-3 sm:grid-cols-[1fr_1fr_6rem]">
                    <Input
                      id={`cat-name-${category.id}`}
                      label="Name"
                      value={draft.name}
                      onChange={(e) => patchDraft(category.id, { name: e.target.value })}
                    />
                    <Input
                      id={`cat-slug-${category.id}`}
                      label="Slug"
                      value={draft.slug}
                      onChange={(e) => patchDraft(category.id, { slug: e.target.value })}
                    />
                    <Input
                      id={`cat-position-${category.id}`}
                      label="Position"
                      inputMode="numeric"
                      value={draft.position}
                      onChange={(e) => patchDraft(category.id, { position: e.target.value })}
                    />
                  </div>
                  <div className="mt-3">
                    <Textarea
                      id={`cat-description-${category.id}`}
                      label="Description"
                      rows={2}
                      value={draft.description}
                      onChange={(e) => patchDraft(category.id, { description: e.target.value })}
                    />
                  </div>
                  <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
                    <Checkbox
                      id={`cat-active-${category.id}`}
                      label="Active"
                      checked={draft.isActive}
                      onChange={(next) => patchDraft(category.id, { isActive: next })}
                    />
                    <span className="font-mono text-2xs uppercase tracking-[0.1em] text-dim">
                      {category.productCount} product{category.productCount === 1 ? '' : 's'}
                    </span>
                    <div className="flex flex-wrap items-center gap-2">
                      <Button
                        variant="ghost"
                        disabled={busyId === category.id}
                        onClick={() => void save(category)}
                      >
                        {busyId === category.id ? 'Saving…' : 'Save'}
                      </Button>
                      <ConfirmButton
                        label="Delete"
                        confirmLabel="Delete it"
                        question="Delete this category?"
                        variant="quiet"
                        disabled={busyId === category.id}
                        onConfirm={() => void remove(category)}
                      />
                    </div>
                  </div>
                  {failed ? (
                    <div className="mt-3">
                      <Notice tone="bad">
                        {failed.code === 'CONFLICT'
                          ? `${failed.message} Reassign its products first.`
                          : failed.message}
                      </Notice>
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
