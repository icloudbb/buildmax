import { useCallback, useEffect, useMemo, useRef, useState } from "react"
import { Button, CollectionFrame, Input, PageHeader, Spinner } from "@buildmax/gui"
import type { ApiArtifact } from "../../lib/api/types"
import { getErrorMessage } from "../../lib/errorMessage"
import { downloadAuthenticated } from "../../lib/download"
import { buildHash } from "../../router"
import { useAuth } from "../../contexts/AuthContext"
import { useSpace } from "../../contexts/SpaceContext"
import { Alert } from "../../components/state/Alert"
import { EmptyState } from "../../components/state/EmptyState"
import { classifyError, deriveResourceState, type RequestError } from "../../state/resourceState"
import {
  artifactContentUrl,
  artifactLabel,
  confirmArtifactDeletion,
  deleteArtifact,
  formatSize,
  listArtifacts,
  mayDelete,
  sourceLabel,
  uploadArtifact,
} from "../../features/artifacts"
import { useStableT, useT } from "../../i18n"
import { useTimestamp } from "../../lib/dateFormat"

const PAGE_SIZE = 50
// Long enough that typing a name sends one request, not one per key.
const SEARCH_DEBOUNCE_MS = 300

/**
 * Every durable file the current space holds.
 *
 * A top-level area rather than a settings tab: an artifact is what work
 * produced, so it is browsed alongside issues and runs, not alongside the
 * knobs that configure the space.
 */
interface ArtifactsProps {
  spaceId: string
}

export function Artifacts({ spaceId }: ArtifactsProps) {
  const t = useT()
  const formatTime = useTimestamp()
  const stableT = useStableT()
  const { token, user } = useAuth()
  const { currentUserRole } = useSpace()
  // null means "not yet successfully fetched", distinct from [] meaning the
  // space genuinely has no artifacts. See deriveResourceState.
  const [itemsData, setItemsData] = useState<ApiArtifact[] | null>(null)
  const [total, setTotal] = useState(0)
  // Starts true so the first paint shows the frame loading, not an empty list.
  const [loading, setLoading] = useState(true)
  const [busyAction, setBusyAction] = useState<{ id: string; kind: "download" | "delete" } | null>(null)
  const [uploading, setUploading] = useState(false)
  const [listError, setListError] = useState<RequestError | null>(null)
  // Upload's own error: a page-level message, since the Upload button is a
  // singleton with no row to associate it with.
  const [uploadError, setUploadError] = useState<string | null>(null)
  // Download/Delete's own error, tagged with which artifact it was, so it
  // renders next to that row instead of a page-level banner.
  const [rowError, setRowError] = useState<{ id: string; message: string } | null>(null)
  const fileInput = useRef<HTMLInputElement>(null)
  const [searchText, setSearchText] = useState("")
  const [search, setSearch] = useState("")
  const [sharedOnly, setSharedOnly] = useState(false)
  // Only the latest request may write the list: a slow answer to an earlier
  // search must not replace the answer to the current one.
  const requestSeq = useRef(0)

  useEffect(() => {
    const timer = window.setTimeout(() => setSearch(searchText.trim()), SEARCH_DEBOUNCE_MS)
    return () => window.clearTimeout(timer)
  }, [searchText])

  const load = useCallback(
    (offset: number) => {
      if (!spaceId || !token) {
        setLoading(false)
        return
      }
      const seq = ++requestSeq.current
      setLoading(true)
      setListError(null)
      listArtifacts(spaceId, token, { limit: PAGE_SIZE, offset, search, sharedOnly })
        .then((res) => {
          if (seq !== requestSeq.current) return
          setItemsData((prev) => (offset === 0 ? res.items : [...(prev ?? []), ...res.items]))
          setTotal(res.total)
        })
        // itemsData from a prior successful fetch (if any) is left in place,
        // so a failed refresh reads as Stale rather than wiping the list.
        .catch((err) => {
          if (seq === requestSeq.current) setListError(classifyError(err, stableT("artifacts.error.load")))
        })
        .finally(() => {
          if (seq === requestSeq.current) setLoading(false)
        })
    },
    [spaceId, token, search, sharedOnly, stableT]
  )
  const filtered = search !== "" || sharedOnly

  useEffect(() => {
    load(0)
  }, [load])

  const itemsState = useMemo(
    () => deriveResourceState({ loading, data: itemsData, error: listError, isEmpty: (data) => data.length === 0 }),
    [loading, itemsData, listError]
  )
  const items = itemsData ?? []

  async function onFileChosen(event: React.ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    // Cleared straight away so choosing the same file twice still fires.
    event.target.value = ""
    if (!file || !spaceId || !token) return
    setUploading(true)
    setUploadError(null)
    try {
      await uploadArtifact(spaceId, token, file)
      load(0)
    } catch (err) {
      setUploadError(getErrorMessage(err, stableT("artifacts.error.upload")))
    } finally {
      setUploading(false)
    }
  }

  async function onDownload(artifact: ApiArtifact) {
    if (!token) return
    setBusyAction({ id: artifact.id, kind: "download" })
    setRowError(null)
    try {
      await downloadAuthenticated(artifactContentUrl(artifact.id), token, artifact.filename)
    } catch (err) {
      setRowError({ id: artifact.id, message: getErrorMessage(err, stableT("artifacts.error.download")) })
    } finally {
      setBusyAction(null)
    }
  }

  async function onDelete(artifact: ApiArtifact) {
    if (!token) return
    if (!confirmArtifactDeletion(artifact, t)) return
    setBusyAction({ id: artifact.id, kind: "delete" })
    setRowError(null)
    try {
      await deleteArtifact(artifact.id, token)
      setItemsData((prev) => (prev ?? []).filter((a) => a.id !== artifact.id))
      setTotal((prev) => Math.max(0, prev - 1))
    } catch (err) {
      setRowError({ id: artifact.id, message: getErrorMessage(err, stableT("artifacts.error.delete")) })
    } finally {
      setBusyAction(null)
    }
  }

  const countLabel = itemsData === null ? null : t("artifacts.count", { count: total })

  return (
    <div className="page-activity">
      <PageHeader
        title={t("artifacts.title")}
        subtitle={t("artifacts.subtitle")}
        actions={
          <>
            <Button
              variant="primary"
              onClick={() => fileInput.current?.click()}
              busy={uploading}
              disabled={!spaceId}
            >
              {t("artifacts.upload")}
            </Button>
            <input
              ref={fileInput}
              type="file"
              className="artifact-list__file-input"
              onChange={onFileChosen}
              hidden
            />
          </>
        }
      />

      {(itemsState.kind === "error" ||
        itemsState.kind === "forbidden" ||
        itemsState.kind === "notFound" ||
        itemsState.kind === "stale") && (
        <Alert
          tone={itemsState.kind === "stale" ? "stale" : itemsState.kind}
          message={itemsState.error.message}
          retry={{ label: t("shell.retry"), onClick: () => load(0) }}
        />
      )}
      {uploadError ? (
        <p className="settings-section__error" role="alert">
          {uploadError}
        </p>
      ) : null}

      <CollectionFrame
        label={t("artifacts.list")}
        loading={itemsState.kind === "loading"}
        toolbar={
          <div className="artifact-list__filters">
            <Input
              type="search"
              className="artifact-list__search"
              value={searchText}
              placeholder={t("artifacts.searchPlaceholder")}
              aria-label={t("artifacts.searchLabel")}
              onChange={(e) => setSearchText(e.target.value)}
            />
            <label className="artifact-list__shared-only">
              <input type="checkbox" checked={sharedOnly} onChange={(e) => setSharedOnly(e.target.checked)} />
              {t("artifacts.sharedOnly")}
            </label>
            {countLabel ? <span className="page-activity__meta">{countLabel}</span> : null}
          </div>
        }
        empty={
          itemsState.kind === "readyEmpty" ? (
            <EmptyState message={filtered ? t("artifacts.noMatch") : t("artifacts.empty")} />
          ) : null
        }
        footer={
          // Loading an older page keeps the rows already shown.
          loading ? (
            <Spinner />
          ) : itemsState.kind !== "forbidden" && itemsState.kind !== "notFound" && items.length < total ? (
            <Button variant="tertiary" onClick={() => load(items.length)}>
              {t("artifacts.showOlder", { count: total - items.length })}
            </Button>
          ) : null
        }
      >
        {itemsState.kind !== "forbidden" && itemsState.kind !== "notFound" && items.length > 0 ? (
          <ul className="artifact-list">
            {items.map((artifact) => (
              <li key={artifact.id} className="artifact-row">
                <div className="artifact-row__main">
                  {/* The name opens the artifact rather than the whole row: the
                      row carries its own buttons, and one cannot nest another. */}
                  <a className="artifact-row__name" href={buildHash({ name: "artifact", artifactId: artifact.id })}>
                    {artifactLabel(artifact)}
                  </a>
                  <span className="artifact-row__meta">
                    {artifact.filename} · {formatSize(artifact.size_bytes)} ·{" "}
                    {sourceLabel(artifact, t)}
                  </span>
                  {artifact.public_links ? (
                    <span className="artifact-row__shared">
                      {t("artifacts.publicLinks", { count: artifact.public_links.live_links })}
                      {artifact.public_links.expires_at
                        ? t("artifacts.publicLinksExpire", { time: formatTime(artifact.public_links.expires_at) })
                        : null}
                    </span>
                  ) : null}
                </div>
                <div className="artifact-row__meta">
                  <time>{formatTime(artifact.created_at)}</time>
                </div>
                <div className="artifact-row__actions">
                  <Button
                    variant="secondary"
                    size="compact"
                    onClick={() => onDownload(artifact)}
                    busy={busyAction?.id === artifact.id && busyAction.kind === "download"}
                    disabled={busyAction?.id === artifact.id}
                  >
                    {t("artifacts.download")}
                  </Button>
                  {mayDelete(artifact, user?.id, currentUserRole) ? (
                    <Button
                      variant="danger"
                      size="compact"
                      onClick={() => void onDelete(artifact)}
                      busy={busyAction?.id === artifact.id && busyAction.kind === "delete"}
                      disabled={busyAction?.id === artifact.id}
                    >
                      {t("artifacts.delete")}
                    </Button>
                  ) : null}
                </div>
                {rowError?.id === artifact.id ? (
                  <p className="settings-section__error" role="alert">
                    {rowError.message}
                  </p>
                ) : null}
              </li>
            ))}
          </ul>
        ) : null}
      </CollectionFrame>
    </div>
  )
}
