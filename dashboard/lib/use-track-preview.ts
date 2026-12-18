"use client"

import * as React from "react"
import { toast } from "sonner"
import { api } from "@/lib/api"
import { useI18n } from "@/lib/i18n"

export type TrackPreview = {
  /** ID of the track currently loaded (playing or buffering), or null. */
  activeId: string | null
  /** True while the active track is buffering before playback starts. */
  loading: boolean
  /** Plays the track, or stops it if it is already the active one. */
  toggle: (id: string) => void
  stop: () => void
}

function clear(audio: HTMLAudioElement) {
  audio.pause()
  audio.removeAttribute("src")
  audio.load()
}

/**
 * In-browser preview of library tracks: one track at a time, streamed from
 * /api/library/:id/download. Playback stops when the component unmounts.
 */
export function useTrackPreview(): TrackPreview {
  const { t } = useI18n()
  const audioRef = React.useRef<HTMLAudioElement | null>(null)
  const [activeId, setActiveId] = React.useState<string | null>(null)
  const [loading, setLoading] = React.useState(false)
  const errorMsg = React.useRef("")
  React.useEffect(() => { errorMsg.current = t("Could not play this track") }, [t])

  React.useEffect(() => {
    const audio = new Audio()
    audio.preload = "auto"
    const onEnded   = () => { setActiveId(null); setLoading(false) }
    const onPlaying = () => setLoading(false)
    const onWaiting = () => setLoading(true)
    const onError   = () => {
      // Ignore errors caused by clearing the src on stop.
      if (!audio.getAttribute("src")) return
      toast.error(errorMsg.current)
      setActiveId(null)
      setLoading(false)
    }
    audio.addEventListener("ended", onEnded)
    audio.addEventListener("playing", onPlaying)
    audio.addEventListener("waiting", onWaiting)
    audio.addEventListener("error", onError)
    audioRef.current = audio
    return () => {
      audio.removeEventListener("ended", onEnded)
      audio.removeEventListener("playing", onPlaying)
      audio.removeEventListener("waiting", onWaiting)
      audio.removeEventListener("error", onError)
      clear(audio)
      audioRef.current = null
    }
  }, [])

  const stop = React.useCallback(() => {
    if (audioRef.current) clear(audioRef.current)
    setActiveId(null)
    setLoading(false)
  }, [])

  const toggle = React.useCallback((id: string) => {
    const audio = audioRef.current
    if (!audio) return
    if (activeId === id) { stop(); return }
    audio.setAttribute("src", api.library.fileUrl(id))
    setActiveId(id)
    setLoading(true)
    audio.play().catch((err: unknown) => {
      // AbortError: play() interrupted by a newer src or a stop — not a failure.
      if (err instanceof DOMException && err.name === "AbortError") return
      setActiveId(null)
      setLoading(false)
    })
  }, [activeId, stop])

  return { activeId, loading, toggle, stop }
}
