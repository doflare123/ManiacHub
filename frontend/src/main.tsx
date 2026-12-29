import { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import {
  Box,
  Layers,
  FolderOpen,
  Plus,
  RefreshCw,
  Search,
  Package,
  Settings2,
  HardDrive,
  Map as MapIcon,
  X,
  Star,
  Trash2,
} from "lucide-react";
import {
  Choose,
  Profiles,
  Save,
  Jar,
  Worlds,
  RemoveProfile,
} from "../wailsjs/go/main/App";
import type { library } from "../wailsjs/go/models";
import { ExportPanel } from "./Export";
import { Notes } from "./Notes";
import "./style.css";

type Profile = library.Profile;
type Draft = library.Request;
const kinds = [
  { id: "pack", label: "Сборка", icon: Layers },
  { id: "world", label: "Сборка + карта", icon: MapIcon },
  { id: "mod", label: "Мод", icon: Package },
];
const kind = (id: string) => kinds.find((k) => k.id === id) ?? kinds[0];
const blank: Draft = {
  ID: "",
  Name: "",
  Kind: "pack",
  Game: "1.20.1",
  Loader: "Forge",
  Path: "",
  World: "",
  Manual: [],
};
const file = (s: string) => s.split(/[\\/]/).pop()!;
function draft(p: Profile): Draft {
  const { ID, Name, Kind, Game, Loader, Path, World, Manual } = p;
  return { ID, Name, Kind, Game, Loader, Path, World, Manual: Manual ?? [] };
}
function App() {
  const [items, setItems] = useState<Profile[]>([]);
  const [current, select] = useState("");
  const [form, edit] = useState<Draft | null>(null);
  const [error, warn] = useState("");
  const [busy, wait] = useState(false);
  const [query, search] = useState("");
  const [tab, view] = useState(0);
  const [worlds, list] = useState<string[]>([]);
  const [hint, hintText] = useState("");
  useEffect(() => {
    Profiles()
      .then(setItems)
      .catch((e) => warn(String(e)));
  }, []);
  useEffect(() => {
    let active = true;
    list([]);
    hintText("");
    if (form?.Kind === "world" && form.Path) {
      hintText("Поиск карт…");
      const timer = setTimeout(
        () =>
          Worlds(form.Path)
            .then((names) => {
              if (active) {
                list(names);
                hintText(names.length ? "" : "В saves нет карт с level.dat");
              }
            })
            .catch((e) => {
              if (active) hintText(String(e));
            }),
        200,
      );
      return () => {
        active = false;
        clearTimeout(timer);
      };
    }
  }, [form?.Path, form?.Kind]);
  const p = items.find((i) => i.ID === current) ?? items[0];
  function show(id: string) {
    select(id);
    search("");
    view(0);
    warn("");
    edit(null);
  }
  function add(k = "pack") {
    warn("");
    edit({ ...blank, Kind: k });
  }
  const removal = useRef<HTMLDialogElement>(null);
  async function removeProject(project: Profile) {
    wait(true);
    warn("");
    try {
      await RemoveProfile(project.ID);
      const index = items.indexOf(project);
      const remaining = items.filter((item) => item.ID !== project.ID);
      setItems(remaining);
      show(remaining[Math.min(index, remaining.length - 1)]?.ID ?? "");
      const id = project.ID;
      for (const key of [
        "export-v1:" + id,
        "notes:" + id + ":ru",
        "notes:" + id + ":en",
        "publish:" + id + ":mr",
        "publish:" + id + ":cf",
      ])
        localStorage.removeItem(key);
    } catch (e) {
      warn(String(e));
    } finally {
      wait(false);
    }
  }
  async function scan(data: Draft) {
    wait(true);
    warn("");
    try {
      const next = await Save(data);
      setItems(await Profiles());
      show(next.ID);
    } catch (e) {
      warn(String(e));
    } finally {
      wait(false);
    }
  }
  async function choose(extra = false) {
    if (!form) return;
    try {
      const path = await (extra || form.Kind === "mod" ? Jar() : Choose());
      if (!path) return;
      if (extra) {
        edit({ ...form, Manual: Array.from(new Set([...form.Manual, path])) });
      } else edit({ ...form, Path: path, World: "" });
    } catch (e) {
      warn(String(e));
    }
  }
  const mods = Object.keys(p?.Mods ?? {}).sort();
  const diff = new Map<string, string>();
  for (const f of p?.Added ?? []) diff.set(f, "Добавлен");
  for (const f of p?.Changed ?? []) diff.set(f, "Изменён");
  for (const f of p?.Removed ?? []) diff.set(f, "Удалён");
  const rows = (tab === 1 ? [...diff.keys()] : mods).filter((f) =>
    f.toLowerCase().includes(query.toLowerCase()),
  );
  const own = new Set((p?.Manual ?? []).map((s) => file(s).toLowerCase()));
  const mod = form?.Kind === "mod";
  return (
    <div className="shell">
      <aside>
        <strong>
          <Box size={29} />
          ManiacHub
        </strong>
        <button className="primary" disabled={busy} onClick={() => add()}>
          <Plus />
          Новый проект
        </button>
        <small>Библиотека · {items.length}</small>
        {items.map((i) => {
          const Icon = kind(i.Kind).icon;
          return (
            <button
              disabled={busy}
              className={p === i && !form ? "selected" : ""}
              key={i.ID}
              onClick={() => show(i.ID)}
              title={i.Path}
            >
              <Icon />
              <span>
                {i.Name}
                <sub>
                  {kind(i.Kind).label} · {i.Game}
                </sub>
              </span>
            </button>
          );
        })}
        <footer>
          <HardDrive size={16} />
          Локальная библиотека
        </footer>
      </aside>
      <main aria-busy={busy}>
        {error && <p role="alert">{error}</p>}
        {form ? (
          <section>
            <small>Библиотека / {kind(form.Kind).label}</small>
            <h1>{form.ID ? "Настройки проекта" : "Новый проект"}</h1>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                scan(form);
              }}
            >
              <fieldset disabled={busy}>
                {!form.ID && (
                  <div className="choices">
                    {kinds.map(({ icon: Icon, label, id }) => (
                      <button
                        type="button"
                        aria-pressed={id === form.Kind}
                        key={id}
                        onClick={() => {
                          warn("");
                          edit({
                            ...form,
                            Kind: id,
                            World: "",
                            ...(mod !== (id === "mod")
                              ? { Path: "", Manual: [] }
                              : {}),
                          });
                        }}
                      >
                        <Icon />
                        {label}
                      </button>
                    ))}
                  </div>
                )}
                <label>
                  Название проекта
                  <input
                    placeholder="По имени файла или папки"
                    value={form.Name}
                    onChange={(e) => edit({ ...form, Name: e.target.value })}
                  />
                </label>
                <label htmlFor="path">
                  {mod ? "Файл мода" : "Папка профиля"}
                </label>
                <div className="line">
                  <input
                    id="path"
                    required
                    readOnly={!!form.ID && !mod}
                    value={form.Path}
                    placeholder={mod ? "Путь к .jar" : "Путь к папке с mods"}
                    onChange={(e) =>
                      edit({ ...form, Path: e.target.value, World: "" })
                    }
                  />
                  {(!form.ID || mod) && (
                    <button type="button" onClick={() => choose()}>
                      <FolderOpen />
                      {form.ID ? "Заменить JAR" : "Обзор"}
                    </button>
                  )}
                </div>
                {form.Kind === "world" && (
                  <label>
                    Карта из saves
                    <select
                      required
                      value={worlds.includes(form.World) ? form.World : ""}
                      onChange={(e) => edit({ ...form, World: e.target.value })}
                    >
                      <option value="">Выберите один мир</option>
                      {worlds.map((n) => (
                        <option key={n}>{n}</option>
                      ))}
                    </select>
                    <sub>{hint || "В проект войдёт только выбранный мир."}</sub>
                  </label>
                )}
                <div className="line">
                  {(["Game", "Loader"] as const).map((k) => (
                    <label key={k}>
                      {k === "Game" ? "Версия Minecraft" : "Загрузчик"}
                      <input
                        required
                        list={k}
                        value={form[k]}
                        onChange={(e) => edit({ ...form, [k]: e.target.value })}
                      />
                    </label>
                  ))}
                </div>
                <datalist id="Loader">
                  {["Forge", "NeoForge", "Fabric", "Quilt"].map((v) => (
                    <option key={v}>{v}</option>
                  ))}
                </datalist>
                {!mod && (
                  <>
                    <button type="button" onClick={() => choose(true)}>
                      <Plus />
                      Добавить свой JAR
                    </button>
                    <sub>
                      Выбери файл из mods или с диска. Файл из mods будет
                      помечен как авторский без дублирования.
                    </sub>
                    {form.Manual.map((path) => (
                      <div className="row" key={path} title={path}>
                        <Star />
                        {file(path)}
                        <button
                          type="button"
                          title="Убрать из авторских"
                          onClick={() =>
                            edit({
                              ...form,
                              Manual: form.Manual.filter((f) => f !== path),
                            })
                          }
                        >
                          <X />
                        </button>
                      </div>
                    ))}
                  </>
                )}
                <div className="line">
                  <button className="primary">
                    {busy ? "Сканирование…" : "Сканировать и сохранить"}
                  </button>
                  <button type="button" onClick={() => show(current)}>
                    Отмена
                  </button>
                </div>
              </fieldset>
            </form>
          </section>
        ) : !p ? (
          <article>
            <div className="tile">
              <Box size={48} />
            </div>
            <h1>Библиотека проектов</h1>
            <p>С чего начнём? Выбери тип первого проекта.</p>
            <div className="choices">
              {kinds.map(({ icon: Icon, label, id }) => (
                <button key={id} onClick={() => add(id)}>
                  <Icon />
                  {label}
                </button>
              ))}
            </div>
          </article>
        ) : (
          <>
            <small>
              {kind(p.Kind).label} / {p.Loader} · {p.Game}
            </small>
            <header>
              <h1>{p.Name}</h1>
              <button
                className="remove-project"
                title="Убрать из библиотеки"
                aria-label="Убрать из библиотеки"
                disabled={busy}
                onClick={() => removal.current?.showModal()}
              >
                <Trash2 />
              </button>
              <button
                title="Настройки проекта"
                disabled={busy}
                onClick={() => edit(draft(p))}
              >
                <Settings2 />
              </button>
              <button
                disabled={busy}
                className="primary"
                onClick={() => scan(draft(p))}
              >
                <RefreshCw />
                {busy ? "Проверка…" : "Сканировать"}
              </button>
            </header>
            <dialog
              ref={removal}
              aria-labelledby="remove-title"
              aria-describedby="remove-info"
              className="remove-dialog"
            >
              <h2 id="remove-title">Убрать «{p.Name}» из библиотеки?</h2>
              <p>
                {kind(p.Kind).label} · {p.Game}
                {p.World && " · " + p.World}
                <br />
                {p.Path}
              </p>
              <p id="remove-info">
                ManiacHub удалит запись проекта, настройки экспорта, привязки
                площадок и черновики релиза. Файлы на диске и опубликованные
                версии сохранятся.
              </p>
              <div>
                <button onClick={() => removal.current?.close()}>Отмена</button>
                <button
                  className="remove-project"
                  onClick={() => {
                    removal.current?.close();
                    removeProject(p);
                  }}
                >
                  Убрать из библиотеки
                </button>
              </div>
            </dialog>
            <p>{p.Path}</p>
            {p.World && (
              <div className="world">
                <MapIcon />
                Карта · {p.World}
                {p.WorldChanged && " · обновлена"}
              </div>
            )}
            <div className="tabs">
              {[
                "Файлы · " + mods.length,
                "Изменения · " + (diff.size + Number(p.WorldChanged)),
                "Текст релиза",
                "Экспорт",
              ].map((label, i) => (
                <button
                  key={i}
                  disabled={busy}
                  className={tab === i ? "active" : ""}
                  onClick={() => {
                    view(i);
                    search("");
                  }}
                >
                  {label}
                </button>
              ))}
            </div>
            <div hidden={tab !== 3}>
              <ExportPanel p={p} key={p.ID + ":" + p.Scanned} lock={wait} />
            </div>
            {tab === 3 ? null : tab === 2 ? (
              <Notes p={p} key={p.ID} />
            ) : (
              <>
                <div className="line">
                  <div className="search">
                    <Search />
                    <input
                      placeholder="Поиск по JAR"
                      value={query}
                      onChange={(e) => search(e.target.value)}
                    />
                  </div>
                  <sub>
                    Проверено {new Date(p.Scanned).toLocaleString("ru-RU")}
                  </sub>
                </div>
                {tab === 1 && <p>Сравнение с предыдущим сканированием</p>}
                {tab === 1 && p.WorldChanged && (
                  <div className="row">
                    <MapIcon />
                    {p.World}
                    <sub>Карта изменена</sub>
                  </div>
                )}
                {rows.map((f) => (
                  <div key={f} className="row">
                    <Package />
                    {f}
                    {own.has(f.toLowerCase()) && <b>Свой мод</b>}
                    <sub>{diff.get(f) ?? "JAR"}</sub>
                  </div>
                ))}
                {!rows.length && !(tab === 1 && p.WorldChanged) && (
                  <p>
                    {query
                      ? "Ничего не найдено"
                      : tab === 1
                        ? "Изменений нет"
                        : "В папке mods нет JAR-файлов"}
                  </p>
                )}
              </>
            )}
          </>
        )}
      </main>
    </div>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
