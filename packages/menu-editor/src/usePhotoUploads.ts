import { useCallback, useEffect, useRef, useState } from "react";
import { useAuth } from "@menuly/auth-ui";
import type { MessageKey } from "@menuly/i18n";
import type { MenuApiKind } from "./menuApi";
import { uploadFile } from "./uploads";

// A file picked on the Photos page, where its upload stands and the dish it is for.
export interface NewPhoto {
  key: number;
  file: File;
  status: "waiting" | "uploading" | "checking" | "ready" | "failed";
  // The dish's ID; "" while none is chosen.
  item: string;
  slow?: boolean;
  asset?: string;
  // Why it failed.
  code?: string;
  // What a Save held against this file and its dish.
  refused?: MessageKey | null;
  // Someone else changed the dish's photo.
  conflict?: boolean;
  // The photo the dish showed when it was chosen for this file (null: none), which a
  // Save says it replaces; not yet known while undefined.
  replaces?: string | null | undefined;
}

// How many files are sent and checked at the same time.
const AT_ONCE = 3;

let keys = 0;

// The files of the Photos page: each is uploaded as it is picked, a few at a time.
export function usePhotoUploads(api: MenuApiKind, rid: string) {
  const { client } = useAuth();
  const [entries, setEntries] = useState<NewPhoto[]>([]);
  const queue = useRef<{ key: number; file: File }[]>([]);
  const running = useRef(0);
  // One for every upload that runs.
  const sending = useRef(new Map<number, AbortController>());
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    const running = sending.current;
    return () => {
      alive.current = false;
      for (const upload of running.values()) upload.abort();
    };
  }, []);

  const update = useCallback(
    (key: number, change: Partial<NewPhoto>) =>
      setEntries((all) => all.map((e) => (e.key === key ? { ...e, ...change } : e))),
    [],
  );

  const pump = useCallback(() => {
    function next() {
      while (alive.current && running.current < AT_ONCE) {
        const job = queue.current.shift();
        if (!job) return;
        const { key, file } = job;
        running.current++;
        update(key, { status: "uploading" });
        const upload = new AbortController();
        sending.current.set(key, upload);
        void uploadFile(client, "photo", api, rid, file, {
          checking: () => update(key, { status: "checking" }),
          slow: () => update(key, { slow: true }),
          stopped: () => upload.signal.aborted || !alive.current,
          signal: upload.signal,
        }).then((result) => {
          sending.current.delete(key);
          running.current--;
          update(
            key,
            result.ok
              ? { status: "ready", asset: result.asset }
              : { status: "failed", code: result.code },
          );
          next();
        });
      }
    }
    next();
  }, [client, api, rid, update]);

  // Answers the keys of the new entries.
  const add = useCallback(
    (files: File[], item: string) => {
      const added = files.map((file): NewPhoto => ({ key: ++keys, file, status: "waiting", item }));
      setEntries((all) => [...all, ...added]);
      queue.current.push(...added);
      pump();
      return added.map((e) => e.key);
    },
    [pump],
  );
  const retry = useCallback(
    ({ key, file }: NewPhoto) => {
      update(key, { status: "waiting", slow: false });
      queue.current.push({ key, file });
      pump();
    },
    [pump, update],
  );
  // Takes files off the page; an upload that runs is cut off and frees its place.
  const remove = useCallback((gone: number[]) => {
    for (const key of gone) sending.current.get(key)?.abort();
    queue.current = queue.current.filter((job) => !gone.includes(job.key));
    setEntries((all) => all.filter((e) => !gone.includes(e.key)));
  }, []);

  return { entries, add, retry, remove, update };
}
