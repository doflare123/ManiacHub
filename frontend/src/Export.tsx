import { useEffect, useState } from "react";
import type { library, release } from "../wailsjs/go/models";
import {
  Inspect,
  Recognize,
  Credentials,
  OpenCredentials,
  OpenExports,
  Export,
  Upload,
  CopyZIP,
} from "../wailsjs/go/main/App";
import {
  Archive,
  CloudUpload,
  FolderOpen,
  RefreshCw,
  Search,
} from "lucide-react";
import "./export.css";
import { Login, Publication } from "./Publication";
import { CancelLogin } from "../wailsjs/go/main/App";

const names: Record<string, string> = {
  mr: "Modrinth · .mrpack",
  cf: "CurseForge · ZIP",
  zip: "Обычный ZIP",
  jar: "Отдельный JAR",
  Google: "Google Drive",
  Yandex: "Яндекс Диск",
};
const size = (n: number) =>
  n < 1048576 ? Math.ceil(n / 1024) + " КБ" : (n / 1048576).toFixed(1) + " МБ";
const group = (e: release.Entry) => e.Path.split("/")[0];
const disks = ["Google", "Yandex"];
type Config = {
  Version: string;
  LoaderVersion: string;
  Author: string;
  Formats: string[];
  excluded: string[];
  folders: string[];
  Google: string;
  Yandex: string;
};
type Props = { p: library.Profile; lock: (v: boolean) => void };
export function ExportPanel({ p, lock }: Props) {
  const [auth, selectAuth] = useState(localStorage.getItem("mr-auth") ?? "pat");
  const single = p.Kind === "mod";
  const key = "export-v1:" + p.ID;
  const [config, configure] = useState<Config>(
    () =>
      JSON.parse(localStorage.getItem(key) ?? "null") ?? {
        Version: "",
        LoaderVersion: "",
        Author: "",
        Formats: single ? ["jar", "zip"] : ["mr", "cf", "zip"],
        folders: [],
        excluded: [],
        Google: "",
        Yandex: "",
      },
  );
  const [plan, preview] = useState<release.Plan>();
  const [ready, keys] = useState<Record<string, boolean>>({});
  const [lookup, states] = useState<Record<string, string>>({});
  const [status, set] = useState("");
  const [error, warn] = useState("");
  const [rights, confirm] = useState(false);
  const [query, search] = useState("");
  const [results, output] = useState<release.Artifact[]>([]);
  const [uploads, update] = useState<Record<string, string>>({});
  useEffect(() => {
    Credentials()
      .then(keys)
      .catch((e) => warn(String(e)));
  }, []);
  function change(v: Partial<Config>) {
    const next = { ...config, ...v };
    configure(next);
    localStorage.setItem(key, JSON.stringify(next));
    if (!("Google" in v || "Yandex" in v)) {
      confirm(false);
      output([]);
    }
  }
  async function run(label: string, fn: () => Promise<void>) {
    warn("");
    set(label);
    lock(true);
    try {
      await fn();
    } catch (e) {
      warn(String(e));
    } finally {
      set("");
      lock(false);
    }
  }
  async function inspect() {
    preview(undefined);
    states({});
    confirm(false);
    output([]);
    const next = await Inspect(p.ID);
    preview(next);
  }
  async function recognize(service: string) {
    if (!plan) return;
    confirm(false);
    output([]);
    try {
      const result = await Recognize(plan.Ticket, service);
      preview(result);
      states((old) => ({
        ...old,
        [service]: service === "mr" ? result.MR : result.CF,
      }));
    } catch (e) {
      states((old) => ({ ...old, [service]: String(e) }));
    }
  }
  const entries = plan?.Entries ?? [];
  const groups = new Map<string, release.Entry[]>();
  const excluded = new Set(config.excluded);
  const included = (e: release.Entry) =>
    group(e) === "saves" ||
    ((group(e) === "mods" || config.folders.includes(group(e))) &&
      !excluded.has(e.Path));
  const selected = entries.filter(included);
  for (const e of entries) {
    const k = group(e);
    if (!groups.has(k)) groups.set(k, []);
    groups.get(k)!.push(e);
  }
  function toggle(list: string[], value: string) {
    return list.includes(value)
      ? list.filter((v) => v !== value)
      : [...list, value];
  }
  function checkGroup(k: string, files: release.Entry[], on: boolean) {
    const omitted = new Set(config.excluded);
    for (const e of files) {
      if (on) omitted.delete(e.Path);
      else omitted.add(e.Path);
    }
    const folders = config.folders.filter((v) => v !== k);
    if (on && k !== "mods") folders.push(k);
    change({ folders, excluded: [...omitted] });
  }
  const platform = config.Formats.some((v) => v === "mr" || v === "cf");
  const inline = selected.filter(
    (e) =>
      group(e) === "mods" &&
      ((config.Formats.includes("mr") && !e.Modrinth) ||
        (config.Formats.includes("cf") && !e.CurseForge)),
  );
  function remoteID(d: string, a: release.Artifact) {
    const folder = d === "Google" ? config.Google : config.Yandex;
    return d + ":" + folder + ":" + a.Path;
  }
  async function uploadOne(d: string, a: release.Artifact) {
    const id = remoteID(d, a);
    if (uploads[id]?.startsWith("✓")) return;
    const folder = d === "Google" ? config.Google : config.Yandex;
    try {
      const msg = await Upload(a.Path, d, folder);
      update((prev) => ({ ...prev, [id]: "✓ " + msg }));
    } catch (e) {
      update((prev) => ({ ...prev, [id]: String(e) }));
    }
  }
  async function build() {
    if (!plan) return;
    output([]);
    update({});
    const result = await Export({
      Ticket: plan.Ticket,
      Version: config.Version.trim(),
      LoaderVersion: config.LoaderVersion.trim(),
      Author: config.Author,
      Paths: selected.map((e) => e.Path),
      Formats: config.Formats,
      Rights: rights,
    });
    output(result);
  }
  return (
    <div className="export">
      <div role="status" className={status || error ? "notice" : ""}>
        {status || error}
        {status === "Вход в Modrinth…" && (
          <button onClick={() => CancelLogin()}>Отменить вход</button>
        )}
      </div>
      <fieldset disabled={!!status}>
        <details className="panel">
          <summary>
            Подключения ·{" "}
            {
              [
                "CurseForge",
                ...disks,
                auth === "pat" ? "Modrinth" : "ModrinthOAuth",
                "CurseForgeUpload",
              ].filter((k) => ready[k]).length
            }{" "}
            из 5
          </summary>
          <p>
            Для поиска на Modrinth ключ не нужен. В Windows выбери «Учётные
            данные Windows» → «Добавить общие учётные данные». Адрес указан
            ниже, имя пользователя — ManiacHub, пароль — ключ или токен без
            префикса.
          </p>
          {["CurseForge", ...disks].map((k) => (
            <div key={k} className="row">
              ManiacHub/{k} ·{" "}
              {k === "CurseForge" ? "Core API key" : "OAuth access token"}
              <sub>{ready[k] ? "Сохранено" : "Нет ключа"}</sub>
            </div>
          ))}
          <div className="bar">
            <button onClick={() => run("Открываю…", OpenCredentials)}>
              Открыть диспетчер Windows
            </button>
            <button
              onClick={() =>
                run("Проверка…", async () => keys(await Credentials()))
              }
            >
              Обновить
            </button>
          </div>
          <Login
            mode={auth}
            select={selectAuth}
            ready={ready}
            refresh={keys}
            run={run}
          />
        </details>
        <div className="bar">
          <button
            className="primary"
            onClick={() => run("Проверяю файлы…", inspect)}
          >
            <RefreshCw />
            {plan ? "Обновить состав" : "Проверить состав"}
          </button>
          <button onClick={() => run("Открываю…", OpenExports)}>
            <FolderOpen />
            Папка экспорта
          </button>
        </div>
        {!plan ? (
          <p>
            Проверка читает файлы с диска. Закрой игру и обнови сканирование,
            если менял моды. Сетевые запросы выполняются отдельно.
          </p>
        ) : (
          <>
            <section className="panel">
              <h3>Распознавание модов</h3>
              <sub>
                В каталоги отправляются хеши и отпечатки всех JAR проекта. Сами
                файлы остаются на компьютере.
              </sub>
              <div className="bar">
                {["mr", "cf"].map((k) => (
                  <div key={k}>
                    <button
                      onClick={() => run("Ищу совпадения…", () => recognize(k))}
                    >
                      <Search />
                      {k === "mr" ? "Modrinth" : "CurseForge"}
                    </button>
                    <sub>{lookup[k] ?? "Не проверено"}</sub>
                  </div>
                ))}
              </div>
            </section>
            <section className="panel">
              <h3>
                Состав · {selected.length} из {entries.length} ·{" "}
                {size(selected.reduce((n, f) => n + f.Size, 0))}
              </h3>
              <input
                placeholder="Поиск по пути файла"
                value={query}
                onChange={(e) => search(e.target.value)}
              />
              {[...groups]
                .sort(([a], [b]) => Number(b === "mods") - Number(a === "mods"))
                .map(([k, files]) => {
                  const shown = files.filter((e) =>
                    e.Path.toLowerCase().includes(query.toLowerCase()),
                  );
                  if (!shown.length) return null;
                  const count = files.filter(included).length;
                  const fixed = k === "saves" || single;
                  return (
                    <details key={k}>
                      <summary>
                        <input
                          type="checkbox"
                          aria-label={"Включить " + k}
                          disabled={fixed}
                          checked={count === files.length}
                          ref={(el) => {
                            if (el)
                              el.indeterminate =
                                count > 0 && count < files.length;
                          }}
                          onChange={(e) =>
                            checkGroup(k, files, e.target.checked)
                          }
                        />
                        {k === "saves" ? "saves / " + p.World : k} · {count} /{" "}
                        {files.length}
                      </summary>
                      <div className="filelist">
                        {shown.map((e) => (
                          <label key={e.Path} className="pick">
                            <input
                              type="checkbox"
                              disabled={fixed}
                              checked={included(e)}
                              onChange={() => {
                                if (
                                  !config.folders.includes(k) &&
                                  k !== "mods"
                                ) {
                                  change({
                                    folders: [...config.folders, k],
                                    excluded: [
                                      ...config.excluded.filter(
                                        (x) => !x.startsWith(k + "/"),
                                      ),
                                      ...files
                                        .filter((i) => i !== e)
                                        .map((i) => i.Path),
                                    ],
                                  });
                                } else
                                  change({
                                    excluded: toggle(config.excluded, e.Path),
                                  });
                              }}
                            />
                            <div>
                              {e.Path}
                              {e.Own && <b>Свой мод</b>}
                              {k === "mods" && (
                                <sub>
                                  Modrinth · {e.Modrinth || "встроенный JAR"}
                                  <br />
                                  CurseForge ·{" "}
                                  {e.CurseForge || "встроенный JAR"}
                                </sub>
                              )}
                            </div>
                            <sub>{size(e.Size)}</sub>
                          </label>
                        ))}
                      </div>
                    </details>
                  );
                })}
              <sub>
                Флажок папки действует на все её файлы. Проверь конфиги и данные
                мира на наличие личных сведений.
              </sub>
            </section>
            <section className="panel">
              <h3>Выпуск</h3>
              <div className="bar">
                {(single ? ["jar", "zip"] : ["mr", "cf", "zip"]).map((k) => (
                  <label className="pick" key={k}>
                    <input
                      type="checkbox"
                      checked={config.Formats.includes(k)}
                      onChange={() =>
                        change({ Formats: toggle(config.Formats, k) })
                      }
                    />
                    {names[k]}
                  </label>
                ))}
              </div>
              <div className="fields">
                <label>
                  Версия релиза
                  <input
                    placeholder="1.0.0"
                    value={config.Version}
                    onChange={(e) => change({ Version: e.target.value })}
                  />
                </label>
                {platform && (
                  <label>
                    Версия {p.Loader}
                    <input
                      placeholder="Точный номер"
                      value={config.LoaderVersion}
                      onChange={(e) =>
                        change({ LoaderVersion: e.target.value })
                      }
                    />
                  </label>
                )}
                {config.Formats.includes("cf") && (
                  <label>
                    Автор
                    <input
                      value={config.Author}
                      onChange={(e) => change({ Author: e.target.value })}
                    />
                  </label>
                )}
              </div>
              {inline.length > 0 && (
                <details className="caution" open>
                  <summary>Встроенные JAR · {inline.length}</summary>Без
                  совпадения файл попадёт в overrides. Для CurseForge проверь
                  допустимость сторонних модов.{" "}
                  {inline.map((e) => (
                    <sub key={e.Path}>
                      {e.Path} ·{" "}
                      {config.Formats.includes("mr") && !e.Modrinth
                        ? "Modrinth "
                        : ""}
                      {config.Formats.includes("cf") && !e.CurseForge
                        ? "CurseForge"
                        : ""}
                    </sub>
                  ))}
                </details>
              )}
              <label className="pick">
                <input
                  type="checkbox"
                  checked={rights}
                  onChange={(e) => confirm(e.target.checked)}
                />
                Я проверил состав и права на распространение всех включённых
                файлов, в том числе встроенных JAR.
              </label>
              <button
                className="primary"
                disabled={
                  !rights ||
                  !selected.length ||
                  !config.Formats.length ||
                  !config.Version.trim() ||
                  (platform && !config.LoaderVersion.trim())
                }
                onClick={() => run("Создаю архивы…", build)}
              >
                <Archive />
                Экспортировать
              </button>
            </section>
            {results.length > 0 && (
              <section className="panel">
                <h3>Результат экспорта</h3>
                {results.map((a) => (
                  <div key={a.Format} className="result">
                    {names[a.Format]} · {a.Error || size(a.Size)}
                    <sub>{a.Path}</sub>
                  </div>
                ))}
                <button onClick={() => run("Открываю…", OpenExports)}>
                  <FolderOpen />
                  Папка экспорта
                </button>
              </section>
            )}
            {results.some((a) => !a.Error && a.Format !== "zip") && (
              <Publication
                key={results.map((a) => a.Path).join("|")}
                p={p}
                artifacts={results}
                mode={auth}
                run={run}
                paths={selected.map((e) => e.Path)}
              />
            )}
            {results.some((a) => a.Path.endsWith(".zip")) && (
              <section className="panel">
                <h3>Загрузка ZIP</h3>
                <p>
                  Пустая папка означает корень диска. Публичный доступ не
                  включается. Google создаёт новый файл, Яндекс не заменяет
                  существующий.
                </p>
                {results
                  .filter((a) => a.Path.endsWith(".zip"))
                  .map((a) => (
                    <div key={a.Path}>
                      <div className="bar">
                        <button
                          disabled={disks.every((d) =>
                            uploads[remoteID(d, a)]?.startsWith("✓"),
                          )}
                          onClick={() =>
                            run("Загрузка на диски…", async () => {
                              for (const d of disks) await uploadOne(d, a);
                            })
                          }
                        >
                          <CloudUpload />
                          На оба диска · {names[a.Format]}
                        </button>
                        <button
                          onClick={() =>
                            run("Копирую ZIP…", async () => {
                              const dest = await CopyZIP(a.Path);
                              if (dest)
                                update((prev) => ({ ...prev, [a.Path]: dest }));
                            })
                          }
                        >
                          <FolderOpen />В папку синхронизации ·{" "}
                          {names[a.Format]}
                        </button>
                      </div>
                      {uploads[a.Path] && (
                        <sub>
                          Скопировано в {uploads[a.Path]}. Синхронизацию
                          выполняет клиент диска.
                        </sub>
                      )}
                    </div>
                  ))}
                {disks.map((d) => (
                  <div className="result" key={d}>
                    <label>
                      {names[d]}
                      <input
                        value={d === "Google" ? config.Google : config.Yandex}
                        onChange={(e) => change({ [d]: e.target.value })}
                        placeholder={
                          d === "Google"
                            ? "ID папки Google Drive"
                            : "Путь к папке Яндекс Диска"
                        }
                      />
                    </label>
                    {results
                      .filter((a) => a.Path.endsWith(".zip"))
                      .map((a) => {
                        const id = remoteID(d, a);
                        const done = uploads[id]?.startsWith("✓");
                        return (
                          <div key={id} className="bar">
                            <button
                              disabled={done}
                              onClick={() =>
                                run("Загружаю в " + names[d] + "…", () =>
                                  uploadOne(d, a),
                                )
                              }
                            >
                              {" "}
                              <CloudUpload />
                              {done ? "Загружено" : "Загрузить"} ·{" "}
                              {names[a.Format]}
                            </button>
                            <sub>{uploads[id]}</sub>
                          </div>
                        );
                      })}
                  </div>
                ))}
              </section>
            )}
          </>
        )}
      </fieldset>
    </div>
  );
}
