"use client"

import * as React from "react"
import { Check, Music2, Pause, Pencil, Play, Plus, Search, Trash2, Upload, X } from "lucide-react"
import { toast } from "sonner"
import { api, type APIChamada, type AppUser } from "@/lib/api"
import { cn } from "@/lib/utils"
import { useI18n } from "@/lib/i18n"
import { Switch } from "@/components/ui/switch"
import { Skeleton } from "@/components/ui/skeleton"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from "@/components/ui/dialog"
import {
  AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent,
  AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { useAppUsers } from "@/components/app-user-link"
import { type Mount } from "../page"

const labelCls = "text-[10.5px] uppercase tracking-wider text-ink-500 font-mono font-medium"

// Must match the server's library.audio_extensions (default list).
const AUDIO_EXTS = [".mp3", ".flac", ".ogg", ".wav", ".aac", ".m4a", ".opus"]
const isAudioFile = (name: string) => AUDIO_EXTS.includes("." + (name.split(".").pop() ?? "").toLowerCase())

function fmtBytes(n: number) {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}

/** Audio announcements on this mount, each assigned to one or more app users. */
export function MountChamadasTab({ mount }: { mount: Mount }) {
  const { t, tn } = useI18n()
  const { users, loading: usersLoading, error: usersError } = useAppUsers()
  const [chamadas, setChamadas] = React.useState<APIChamada[] | null>(null)
  const [error, setError]       = React.useState<string | null>(null)
  const [editing, setEditing]   = React.useState<APIChamada | "new" | null>(null)
  const [deleteTarget, setDeleteTarget] = React.useState<APIChamada | null>(null)
  const [deleting, setDeleting] = React.useState(false)
  // Dashboard preview: the <audio> below plays whichever Chamada is selected.
  const [playingId, setPlayingId] = React.useState<string | null>(null)
  const playing = chamadas?.find(c => c.id === playingId)

  const linkedUsers = React.useMemo(() => users.filter(u => u.mountId === mount.name), [users, mount.name])

  const load = React.useCallback(() => {
    api.chamadas.list(mount.name)
      .then(list => { setChamadas(list); setError(null) })
      .catch((e: unknown) => setError(e instanceof Error ? e.message : t("Failed to load chamadas")))
  }, [mount.name, t])

  React.useEffect(() => { load() }, [load])

  const togglePlay = (c: APIChamada) => setPlayingId(id => id === c.id ? null : c.id)

  async function toggleEnabled(c: APIChamada) {
    setChamadas(list => list?.map(x => x.id === c.id ? { ...x, enabled: !c.enabled } : x) ?? null)
    try {
      const saved = await api.chamadas.update(mount.name, c.id, { name: c.name, enabled: !c.enabled, users: c.users })
      setChamadas(list => list?.map(x => x.id === c.id ? saved : x) ?? null)
    } catch (e: unknown) {
      setChamadas(list => list?.map(x => x.id === c.id ? c : x) ?? null)
      toast.error(e instanceof Error ? t(e.message) : t("Failed to update chamada"))
    }
  }

  async function handleDelete() {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      await api.chamadas.delete(mount.name, deleteTarget.id)
      if (playingId === deleteTarget.id) setPlayingId(null)
      setChamadas(list => list?.filter(x => x.id !== deleteTarget.id) ?? null)
      toast.success(t("Chamada deleted"))
      setDeleteTarget(null)
    } catch (e: unknown) {
      toast.error(e instanceof Error ? t(e.message) : t("Failed to delete chamada"))
    } finally {
      setDeleting(false)
    }
  }

  function onSaved(saved: APIChamada, created: boolean) {
    setChamadas(list => {
      const rest = (list ?? []).filter(x => x.id !== saved.id)
      return [...rest, saved].sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: "base" }))
    })
    // A replaced file must not keep playing the old audio.
    if (playingId === saved.id) setPlayingId(null)
    toast.success(created ? t("Chamada created") : t("Chamada saved"))
    setEditing(null)
  }

  return (
    <div className="space-y-4">
      {playing && (
        <audio
          key={playing.id}
          // updated_at busts the browser cache after the file is replaced.
          src={`${api.chamadas.fileUrl(mount.name, playing.id)}?v=${encodeURIComponent(playing.updated_at)}`}
          autoPlay
          onEnded={() => setPlayingId(null)}
          onError={() => { setPlayingId(null); toast.error(t("Could not play the audio file")) }}
          className="hidden"
        />
      )}
      <div className="flex items-center justify-between gap-3">
        <div>
          <p className={labelCls}>{t("Chamadas")}</p>
          <p className="mt-1 text-[12px] text-ink-500">
            {t("Audio files the app plays for the users assigned to them.")}
          </p>
        </div>
        <button
          onClick={() => setEditing("new")}
          className="flex shrink-0 items-center gap-1.5 h-8 px-3 bg-k-500 hover:bg-k-400 text-white text-[12.5px] font-semibold transition-colors"
        >
          <Plus className="h-3.5 w-3.5" /> {t("Add Chamada")}
        </button>
      </div>

      <div className="rounded-md border border-ink-800 bg-ink-950/40">
        {error ? (
          <p className="px-3 py-6 text-center text-[12px] text-red-400">{t(error)}</p>
        ) : chamadas === null ? (
          <div className="space-y-2 p-3">
            <Skeleton className="h-4 w-56" />
            <Skeleton className="h-4 w-44" />
          </div>
        ) : chamadas.length === 0 ? (
          <div className="flex flex-col items-center gap-2 px-3 py-10 text-center text-ink-500">
            <Music2 className="h-7 w-7 opacity-20" />
            <p className="text-[12px]">{t("No chamadas yet")}</p>
            <button onClick={() => setEditing("new")} className="text-[11.5px] text-k-400 hover:text-k-300 transition-colors">
              {t("Create one →")}
            </button>
          </div>
        ) : (
          <div className="divide-y divide-ink-800">
            {chamadas.map(c => (
              <div key={c.id} className="group flex items-center gap-3 px-3 py-2.5">
                <button
                  onClick={() => togglePlay(c)}
                  title={playingId === c.id ? t("Pause") : t("Play")}
                  aria-label={playingId === c.id ? t("Pause") : t("Play")}
                  className="h-7 w-7 shrink-0 flex items-center justify-center border border-ink-800 text-ink-400 hover:text-ink-100 hover:bg-ink-800 transition-colors"
                >
                  {playingId === c.id ? <Pause className="h-3 w-3" /> : <Play className="h-3 w-3" />}
                </button>
                <div className="min-w-0 flex-1">
                  <p className={cn("truncate text-[13px] font-medium", c.enabled ? "text-ink-100" : "text-ink-500")}>{c.name}</p>
                  <p className="truncate font-mono text-[11px] text-ink-500" title={c.file_name}>
                    {c.file_name} · {fmtBytes(c.file_size)}
                  </p>
                </div>
                <div className="hidden sm:block min-w-0 max-w-[40%] text-right">
                  <p className="text-[11.5px] text-ink-300">{tn(c.users.length, "{n} user", "{n} users")}</p>
                  <p className="truncate text-[11px] text-ink-500" title={c.users.join("\n")}>
                    {c.users.slice(0, 2).join(", ")}{c.users.length > 2 ? ` +${c.users.length - 2}` : ""}
                  </p>
                </div>
                <Switch
                  checked={c.enabled}
                  onCheckedChange={() => toggleEnabled(c)}
                  aria-label={t("Enabled")}
                  className="data-[state=checked]:bg-k-500"
                />
                <div className="flex items-center gap-0.5">
                  <button
                    onClick={() => setEditing(c)}
                    title={t("Edit")}
                    aria-label={t("Edit")}
                    className="h-7 w-7 flex items-center justify-center text-ink-500 hover:text-ink-100 transition-colors"
                  >
                    <Pencil className="h-3.5 w-3.5" />
                  </button>
                  <button
                    onClick={() => setDeleteTarget(c)}
                    title={t("Delete")}
                    aria-label={t("Delete")}
                    className="h-7 w-7 flex items-center justify-center text-ink-500 hover:text-red-400 transition-colors"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {editing && (
        <ChamadaDialog
          mountName={mount.name}
          existing={editing === "new" ? undefined : editing}
          linkedUsers={linkedUsers}
          usersLoading={usersLoading}
          usersError={usersError}
          onClose={() => setEditing(null)}
          onSaved={onSaved}
        />
      )}

      <AlertDialog open={!!deleteTarget} onOpenChange={v => !v && !deleting && setDeleteTarget(null)}>
        <AlertDialogContent className="bg-ink-950 border-ink-800 text-ink-100">
          <AlertDialogHeader>
            <AlertDialogTitle className="text-[15px]">{t("Delete chamada?")}</AlertDialogTitle>
            <AlertDialogDescription className="text-ink-400 text-[12.5px]">
              <span className="font-mono text-ink-300">{deleteTarget?.name}</span>
              <br />
              {t("Its audio file is deleted too, and the app users assigned to it will no longer receive it.")}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel className="bg-transparent border-ink-700 text-ink-300 hover:bg-ink-800 hover:text-ink-100 text-[12.5px]">
              {t("Cancel")}
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={(e) => { e.preventDefault(); handleDelete() }}
              disabled={deleting}
              className="bg-red-600 text-white hover:bg-red-700 text-[12.5px] flex items-center gap-1.5"
            >
              {deleting
                ? <span className="h-3.5 w-3.5 rounded-full border-2 border-white/30 border-t-white animate-spin" />
                : <X className="h-3.5 w-3.5" />}
              {t("Delete")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}

// ── Add / edit dialog ─────────────────────────────────────────────────────────

function ChamadaDialog({
  mountName, existing, linkedUsers, usersLoading, usersError, onClose, onSaved,
}: {
  mountName:    string
  existing?:    APIChamada
  linkedUsers:  AppUser[]
  usersLoading: boolean
  usersError:   string | null
  onClose:      () => void
  onSaved:      (c: APIChamada, created: boolean) => void
}) {
  const { t, tn } = useI18n()
  const [name, setName]         = React.useState(existing?.name ?? "")
  const [enabled, setEnabled]   = React.useState(existing?.enabled ?? true)
  const [selected, setSelected] = React.useState<Set<string>>(() => new Set(existing?.users ?? []))
  const [file, setFile]         = React.useState<File | null>(null)
  const [search, setSearch]     = React.useState("")
  const [dragOver, setDragOver] = React.useState(false)
  const [saving, setSaving]     = React.useState(false)
  const [progress, setProgress] = React.useState(0)
  const inputRef = React.useRef<HTMLInputElement>(null)

  // Users linked to this mount, plus any already assigned that have since been
  // moved to another mount — so saving doesn't silently drop them.
  const options = React.useMemo(() => {
    const linked = linkedUsers.map(u => ({ email: u.email, enabled: u.enabled, stale: false }))
    const known = new Set(linked.map(u => u.email))
    const stale = (existing?.users ?? []).filter(e => !known.has(e)).map(email => ({ email, enabled: true, stale: true }))
    return [...linked, ...stale].sort((a, b) => a.email.localeCompare(b.email))
  }, [linkedUsers, existing])

  const q = search.trim().toLowerCase()
  const visible = q ? options.filter(o => o.email.toLowerCase().includes(q)) : options
  const allVisibleSelected = visible.length > 0 && visible.every(o => selected.has(o.email))

  const toggle = (email: string) =>
    setSelected(prev => {
      const n = new Set(prev)
      if (n.has(email)) n.delete(email)
      else n.add(email)
      return n
    })
  const toggleAllVisible = () =>
    setSelected(prev => {
      const n = new Set(prev)
      for (const o of visible) {
        if (allVisibleSelected) n.delete(o.email)
        else n.add(o.email)
      }
      return n
    })

  function pickFile(files: FileList | null) {
    const f = files?.[0]
    if (!f) return
    if (!isAudioFile(f.name)) {
      toast.error(t("Unsupported format. Use MP3, FLAC, OGG, WAV, AAC, M4A or Opus."))
      return
    }
    setFile(f)
  }

  const hasFile = !!file || !!existing
  const valid = name.trim() !== "" && selected.size > 0 && hasFile

  async function handleSave() {
    if (!valid || saving) return
    setSaving(true)
    setProgress(0)
    const body = { name: name.trim(), enabled, users: [...selected], file }
    try {
      const saved = existing
        ? await api.chamadas.update(mountName, existing.id, body, setProgress)
        : await api.chamadas.create(mountName, body, setProgress)
      onSaved(saved, !existing)
    } catch (e: unknown) {
      toast.error(e instanceof Error ? t(e.message) : t("Failed to save chamada"))
      setSaving(false)
    }
  }

  return (
    <Dialog open onOpenChange={v => !v && !saving && onClose()}>
      <DialogContent className="sm:max-w-lg bg-ink-950 border-ink-800 text-ink-100">
        <DialogHeader>
          <DialogTitle className="text-[15px] font-semibold">
            {existing ? t("Edit Chamada") : t("Add Chamada")}
          </DialogTitle>
          <DialogDescription className="text-[12px] text-ink-500">
            {t("Mount")} <span className="font-mono text-ink-300">{mountName}</span>
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-5 py-1 min-w-0">
          {/* Name */}
          <div className="space-y-1.5">
            <Label htmlFor="chamada-name" className="text-[12px] text-ink-400 font-mono">{t("Name")}</Label>
            <Input
              id="chamada-name"
              value={name}
              onChange={e => setName(e.target.value)}
              placeholder={t("e.g. Opening announcement")}
              maxLength={200}
              className="text-[13px] bg-ink-900 border-ink-700 text-ink-100 placeholder:text-ink-600"
            />
          </div>

          {/* Enabled */}
          <div className="flex items-center justify-between rounded-lg border border-ink-800 bg-ink-900/30 px-3 py-2.5">
            <div>
              <p className="text-[12.5px] font-medium text-ink-200">{t("Enabled")}</p>
              <p className="text-[11px] text-ink-500">{t("Disabled chamadas are not sent to the app")}</p>
            </div>
            <Switch checked={enabled} onCheckedChange={setEnabled} className="data-[state=checked]:bg-k-500" />
          </div>

          {/* Assign */}
          <div className="space-y-1.5">
            <div className="flex items-center justify-between">
              <Label className="text-[12px] text-ink-400 font-mono">{t("Assign to")}</Label>
              <span className="text-[11px] text-ink-500 font-mono">{tn(selected.size, "{n} selected", "{n} selected")}</span>
            </div>
            <div className="rounded-md border border-ink-800 bg-ink-900/30">
              {usersLoading ? (
                <div className="space-y-2 p-3">
                  <Skeleton className="h-4 w-48" />
                  <Skeleton className="h-4 w-40" />
                </div>
              ) : usersError ? (
                <p className="px-3 py-4 text-center text-[12px] text-red-400">{t(usersError)}</p>
              ) : options.length === 0 ? (
                <p className="px-3 py-4 text-center text-[12px] text-ink-500">
                  {t("No app users are linked to this mount. Link them in the App Users tab first.")}
                </p>
              ) : (
                <>
                  <div className="flex items-center gap-2 border-b border-ink-800 px-2 py-1.5">
                    <Checkbox
                      checked={allVisibleSelected ? true : visible.some(o => selected.has(o.email)) ? "indeterminate" : false}
                      onCheckedChange={toggleAllVisible}
                      aria-label={t("Select all")}
                      className="ml-1"
                    />
                    <div className="relative flex-1">
                      <Search className="pointer-events-none absolute left-2 top-1/2 h-3 w-3 -translate-y-1/2 text-ink-500" />
                      <input
                        type="search"
                        value={search}
                        onChange={e => setSearch(e.target.value)}
                        placeholder={t("Search by e-mail")}
                        aria-label={t("Search by e-mail")}
                        className="h-7 w-full bg-transparent pl-7 pr-2 text-[12px] text-ink-100 placeholder:text-ink-600 focus:outline-none"
                      />
                    </div>
                  </div>
                  <div className="max-h-48 overflow-y-auto overscroll-contain">
                    {visible.length === 0 ? (
                      <p className="px-3 py-4 text-center text-[12px] text-ink-500">{t("No users found")}</p>
                    ) : visible.map(o => (
                      <label key={o.email} className="flex cursor-pointer items-center gap-2.5 px-3 py-1.5 hover:bg-ink-800/40">
                        <Checkbox checked={selected.has(o.email)} onCheckedChange={() => toggle(o.email)} />
                        <span className={cn("truncate text-[12.5px]", o.enabled ? "text-ink-100" : "text-ink-500")}>{o.email}</span>
                        {!o.enabled && <span className="shrink-0 text-[10.5px] font-mono text-ink-600">{t("disabled")}</span>}
                        {o.stale && <span className="shrink-0 text-[10.5px] font-mono text-amber-500/80">{t("not linked to this mount")}</span>}
                      </label>
                    ))}
                  </div>
                </>
              )}
            </div>
          </div>

          {/* Upload */}
          <div className="space-y-1.5">
            <Label className="text-[12px] text-ink-400 font-mono">{t("Audio file")}</Label>
            <input
              ref={inputRef}
              type="file"
              accept={AUDIO_EXTS.join(",") + ",audio/*"}
              onChange={e => { pickFile(e.target.files); e.target.value = "" }}
              className="hidden"
            />
            {file || existing ? (
              <div className="flex items-center gap-2.5 rounded-md border border-ink-800 bg-ink-900/30 px-3 py-2">
                <Music2 className="h-4 w-4 shrink-0 text-k-500" />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-[12.5px] text-ink-100" title={file?.name ?? existing?.file_name}>
                    {file?.name ?? existing?.file_name}
                  </p>
                  <p className="font-mono text-[11px] text-ink-500">
                    {fmtBytes(file?.size ?? existing?.file_size ?? 0)}
                    {file && existing && ` · ${t("replaces the current file")}`}
                  </p>
                </div>
                <button
                  type="button"
                  onClick={() => inputRef.current?.click()}
                  disabled={saving}
                  className="shrink-0 text-[11.5px] text-k-400 hover:text-k-300 disabled:opacity-50"
                >
                  {t("Replace")}
                </button>
                {file && (
                  <button
                    type="button"
                    onClick={() => setFile(null)}
                    disabled={saving}
                    title={t("Remove")}
                    aria-label={t("Remove")}
                    className="shrink-0 text-ink-500 hover:text-red-400 disabled:opacity-50"
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                )}
              </div>
            ) : (
              <button
                type="button"
                onClick={() => inputRef.current?.click()}
                onDragOver={e => { e.preventDefault(); setDragOver(true) }}
                onDragLeave={() => setDragOver(false)}
                onDrop={e => { e.preventDefault(); setDragOver(false); pickFile(e.dataTransfer.files) }}
                className={cn(
                  "flex w-full flex-col items-center gap-1.5 rounded-md border-2 border-dashed px-4 py-6 text-center transition-colors",
                  dragOver ? "border-k-500/60 bg-k-500/5" : "border-ink-700 hover:border-ink-600",
                )}
              >
                <Upload className="h-6 w-6 text-ink-500" />
                <span className="text-[12.5px] text-ink-200">{t("Drop an audio file here or click to choose")}</span>
                <span className="text-[11px] text-ink-500">MP3, FLAC, OGG, WAV, AAC, M4A, Opus</span>
              </button>
            )}
          </div>

          {saving && file && (
            <div className="space-y-1">
              <div className="h-1 w-full overflow-hidden bg-ink-800">
                <div className="h-full bg-k-500 transition-[width]" style={{ width: `${progress}%` }} />
              </div>
              <p className="text-right font-mono text-[11px] text-ink-500">{progress}%</p>
            </div>
          )}
        </div>

        <DialogFooter className="gap-2">
          <button
            onClick={onClose}
            disabled={saving}
            className="px-3 py-1.5 text-[12.5px] text-ink-400 hover:text-ink-200 disabled:opacity-50 transition-colors"
          >
            {t("Cancel")}
          </button>
          <button
            onClick={handleSave}
            disabled={!valid || saving}
            className="flex items-center gap-1.5 px-3 py-1.5 rounded text-[12.5px] font-medium bg-k-500 text-white hover:bg-k-600 disabled:opacity-50 transition-colors"
          >
            {saving
              ? <span className="h-3.5 w-3.5 rounded-full border-2 border-white/30 border-t-white animate-spin" />
              : <Check className="h-3.5 w-3.5" />}
            {existing ? t("Save changes") : t("Create Chamada")}
          </button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
