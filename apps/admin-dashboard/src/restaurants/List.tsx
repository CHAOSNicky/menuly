import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { Link } from "react-router";
import { useT } from "@menuly/i18n";
import { TableRegion } from "@menuly/dashboard-shell";
import { Field, useAuth } from "@menuly/auth-ui";
import { listAssignees, listRestaurants, KINDS } from "../adminApi";
import type { Assignee, RestaurantKind, RestaurantSummary } from "../adminApi";
import { LoadError } from "../LoadError";

type Filters = { assignee: string; kind: "" | RestaurantKind; q: string };

type Page =
  | { status: "loading" }
  | { status: "error" }
  | {
      status: "ready";
      rows: RestaurantSummary[];
      next: string | null;
      more: "idle" | "busy" | "error";
    };

function query(filters: Filters, cursor?: string) {
  return {
    ...(filters.assignee === "all" ? {} : { assignee: filters.assignee }),
    ...(filters.kind === "" ? {} : { kind: filters.kind }),
    ...(filters.q === "" ? {} : { q: filters.q }),
    ...(cursor === undefined ? {} : { cursor }),
  };
}

// The restaurants of the filters, 50 to a page. Keyed by the filters, so a change starts
// from the first page.
function Rows({ filters, assignees }: { filters: Filters; assignees: Assignee[] }) {
  const t = useT();
  const { client } = useAuth();
  const [page, setPage] = useState<Page>({ status: "loading" });
  const [tick, setTick] = useState(0);

  useEffect(() => {
    let current = true;
    listRestaurants(client, query(filters)).then(
      (result) => {
        if (!current) return;
        const data = result.data;
        setPage(
          result.ok && data
            ? { status: "ready", rows: data.restaurants, next: data.next_cursor, more: "idle" }
            : { status: "error" },
        );
      },
      () => {
        if (current) setPage({ status: "error" });
      },
    );
    return () => {
      current = false;
    };
  }, [client, filters, tick]);

  async function more(current: Extract<Page, { status: "ready" }>) {
    if (current.next === null) return;
    setPage({ ...current, more: "busy" });
    try {
      const result = await listRestaurants(client, query(filters, current.next));
      const data = result.data;
      setPage(
        result.ok && data
          ? {
              status: "ready",
              rows: [...current.rows, ...data.restaurants],
              next: data.next_cursor,
              more: "idle",
            }
          : { ...current, more: "error" },
      );
    } catch {
      setPage({ ...current, more: "error" });
    }
  }

  if (page.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (page.status === "error") {
    return (
      <LoadError
        message="admin.list.load_failed"
        onRetry={() => {
          setPage({ status: "loading" });
          setTick((n) => n + 1);
        }}
      />
    );
  }
  if (page.rows.length === 0) return <p>{t("admin.list.empty")}</p>;
  const names = new Map(assignees.map((a) => [a.id, a.full_name]));
  return (
    <>
      <TableRegion label={t("admin.list.table_label")}>
        <table className="shell-table">
          <thead>
            <tr>
              <th scope="col">{t("admin.list.col.name")}</th>
              <th scope="col">{t("admin.list.col.slug")}</th>
              <th scope="col">{t("admin.list.col.kind")}</th>
              <th scope="col">{t("admin.list.col.status")}</th>
              <th scope="col">{t("admin.list.col.assignee")}</th>
              <th scope="col">{t("admin.list.col.created")}</th>
            </tr>
          </thead>
          <tbody>
            {page.rows.map((r) => (
              <tr key={r.id}>
                <td>
                  <Link to={`/restaurants/${r.id}`}>{r.display_name}</Link>
                </td>
                <td>{r.slug}</td>
                <td>{t(`admin.kind.${r.kind}`)}</td>
                <td>{t(`restaurant.status.${r.status}`)}</td>
                <td>
                  {r.assigned_to ? (names.get(r.assigned_to) ?? "…") : t("admin.assignee.none")}
                </td>
                <td>{r.created_at.slice(0, 10)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </TableRegion>
      {page.more === "error" ? (
        <p role="alert" className="auth-error">
          {t("admin.list.load_failed")}
        </p>
      ) : null}
      {page.next !== null ? (
        <button
          type="button"
          className="auth-primary"
          disabled={page.more === "busy"}
          onClick={() => void more(page)}
        >
          {t("admin.list.more")}
        </button>
      ) : null}
    </>
  );
}

export function RestaurantList() {
  const t = useT();
  const { client } = useAuth();
  const [filters, setFilters] = useState<Filters>({ assignee: "me", kind: "", q: "" });
  const [search, setSearch] = useState("");
  const [assignees, setAssignees] = useState<Assignee[]>([]);

  useEffect(() => {
    let current = true;
    listAssignees(client).then(
      (result) => {
        if (current && result.ok && result.data) setAssignees(result.data.assignees);
      },
      () => undefined,
    );
    return () => {
      current = false;
    };
  }, [client]);

  function submit(event: FormEvent) {
    event.preventDefault();
    setFilters({ ...filters, q: search.trim().slice(0, 100) });
  }

  return (
    <>
      <h1>{t("admin.restaurants.title")}</h1>
      <p>
        <Link to="/restaurants/new">{t("admin.list.new")}</Link>
      </p>
      <form className="shell-filters" onSubmit={submit}>
        <div className="auth-field">
          <label htmlFor="filter-assignee">{t("admin.field.assignee")}</label>
          <select
            id="filter-assignee"
            className="shell-select"
            value={filters.assignee}
            onChange={(e) => setFilters({ ...filters, assignee: e.target.value })}
          >
            <option value="me">{t("admin.assignee.me")}</option>
            <option value="all">{t("admin.assignee.all")}</option>
            <option value="none">{t("admin.assignee.none")}</option>
            {assignees.map((a) => (
              <option key={a.id} value={a.id}>
                {a.full_name}
              </option>
            ))}
          </select>
        </div>
        <div className="auth-field">
          <label htmlFor="filter-kind">{t("admin.field.kind")}</label>
          <select
            id="filter-kind"
            className="shell-select"
            value={filters.kind}
            onChange={(e) => setFilters({ ...filters, kind: e.target.value as Filters["kind"] })}
          >
            <option value="">{t("admin.kind.all")}</option>
            {KINDS.map((k) => (
              <option key={k} value={k}>
                {t(`admin.kind.${k}`)}
              </option>
            ))}
          </select>
        </div>
        <Field label={t("admin.list.search")} value={search} onChange={setSearch} maxLength={100} />
        <button type="submit" className="auth-primary">
          {t("admin.list.search_button")}
        </button>
      </form>
      <Rows
        key={`${filters.assignee}|${filters.kind}|${filters.q}`}
        filters={filters}
        assignees={assignees}
      />
    </>
  );
}
