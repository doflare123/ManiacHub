import { useState } from "react";
import type { library, publish, release } from "../wailsjs/go/models";
import {
  Publish,
  LoginModrinth,
  CheckModrinth,
  Credentials,
} from "../wailsjs/go/main/App";
import { changes } from "./Notes";
import { Send } from "lucide-react";

type Run = (label: string, fn: () => Promise<void>) => Promise<void>;
type Keys = Record<string, boolean>;
export function Login({
  mode,
  select,
  ready,
  refresh,
  run,
}: {
  mode: string;
  select: (x: string) => void;
  ready: Keys;
  refresh: (x: Keys) => void;
  run: Run;
}) {
  const [id, setID] = useState(localStorage.getItem("modrinth-client") ?? "");
  const [name, user] = useState("");
  async function connect(browser: boolean) {
    user("");
    const result = browser
      ? await LoginModrinth(id)
      : await CheckModrinth(mode);
    user(result);
    refresh(await Credentials());
  }
  return (
    <>
      <h3>Публикация на Modrinth</h3>
      <label>
        Способ входа
        <select
          value={mode}
          onChange={(e) => {
            user("");
            select(e.target.value);
            localStorage.setItem("mr-auth", e.target.value);
          }}
        >
          <option value="pat">Персональный токен</option>
          <option value="oauth">OAuth в браузере</option>
        </select>
      </label>
      <sub>
        Права приложения или токена · USER_READ, PROJECT_READ, VERSION_CREATE
      </sub>
      {mode === "pat" ? (
        <p>
          Сохрани персональный токен под именем ManiacHub/Modrinth в диспетчере
          Windows.
        </p>
      ) : (
        <>
          <p>
            В настройках OAuth-приложения Modrinth укажи адрес возврата{" "}
            <code>http://127.0.0.1:49173/modrinth/callback</code>. Сохрани
            Client Secret в Windows под именем ManiacHub/ModrinthClientSecret.
          </p>
          <label>
            Client ID
            <input
              placeholder="Идентификатор приложения"
              value={id}
              onChange={(e) => {
                setID(e.target.value);
                localStorage.setItem("modrinth-client", e.target.value);
              }}
            />
          </label>
        </>
      )}
      <div className="bar">
        {mode === "oauth" && (
          <button
            disabled={!id.trim()}
            onClick={() => run("Вход в Modrinth…", () => connect(true))}
          >
            Войти в браузере
          </button>
        )}
        <button onClick={() => run("Проверяю Modrinth…", () => connect(false))}>
          Проверить вход
        </button>
        <sub>
          {name
            ? "Аккаунт · " + name
            : ready[mode === "pat" ? "Modrinth" : "ModrinthOAuth"]
              ? "Токен сохранён"
              : "Нет токена"}
        </sub>
      </div>
      <h3>Публикация на CurseForge</h3>
      <p>
        Сохрани токен автора для Upload API под именем
        ManiacHub/CurseForgeUpload. Ключ Core API используется только для
        поиска.
      </p>
      <sub>
        {ready.CurseForgeUpload ? "Токен автора сохранён" : "Нет токена автора"}
      </sub>
    </>
  );
}

type Site = "mr" | "cf";
const sites: Site[] = ["mr", "cf"];
const labels = { mr: "Modrinth", cf: "CurseForge" };
type Props = {
  p: library.Profile;
  artifacts: release.Artifact[];
  mode: string;
  run: Run;
  paths: string[];
};
export function Publication({ p, artifacts, mode, run, paths }: Props) {
  const prefix = "publish:" + p.ID + ":";
  const [target, setTarget] = useState({
    mr: localStorage.getItem(prefix + "mr") ?? "",
    cf: localStorage.getItem(prefix + "cf") ?? "",
  });
  const [selected, choose] = useState<Site[]>([]);
  const [title, rename] = useState(
    (p.Name + " " + artifacts[0].Version).slice(0, 64),
  );
  const [channel, setChannel] = useState("release");
  const [notes, edit] = useState("");
  const [review, show] = useState(false);
  const [outcomes, save] = useState<Record<string, publish.Result>>({});
  const [retry, allow] = useState(false);
  const file = (site: Site) =>
    artifacts.find(
      (a) => !a.Error && (a.Format === site || a.Format === "jar"),
    );
  const key = (site: Site) => site + ":" + target[site].trim();
  const pending = selected.filter((s) => !outcomes[key(s)]?.ID);
  const uncertain = pending.some((s) => outcomes[key(s)]?.Unknown);
  function fromNotes() {
    const k = "notes:" + p.ID;
    edit(
      [
        localStorage.getItem(k + ":ru"),
        changes(p, false),
        localStorage.getItem(k + ":en"),
        changes(p, true),
      ]
        .filter(Boolean)
        .join("\n\n"),
    );
  }
  function reset() {
    show(false);
    allow(false);
  }
  async function send() {
    for (const site of pending) {
      const a = file(site);
      if (!a) continue;
      let result: publish.Result;
      try {
        result = await Publish({
          Platform: site,
          Target: target[site].trim(),
          Path: a.Path,
          Title: title.trim(),
          Channel: channel,
          Changelog: notes.trim(),
          Auth: mode,
          Confirmed: review,
          RetryUnknown: retry && !!outcomes[key(site)]?.Unknown,
        });
      } catch (e) {
        result = {
          ID: "",
          Message: String(e),
          Unknown: String(e).includes("Неизвестен результат"),
        };
      }
      save((prev) => ({ ...prev, [key(site)]: result }));
    }
    allow(false);
  }
  return (
    <section className="panel publish">
      <h3>Публикация новой версии</h3>
      <p>
        Выбери существующие проекты. Токены и способ входа настраиваются в
        «Подключениях».
      </p>
      {sites.map((s) => {
        const a = file(s);
        const active = selected.includes(s);
        const result = outcomes[key(s)];
        return (
          <div key={s} className="result">
            <label className="pick">
              <input
                type="checkbox"
                disabled={!a}
                checked={active}
                onChange={() => {
                  reset();
                  choose(
                    active ? selected.filter((v) => v !== s) : [...selected, s],
                  );
                }}
              />
              {labels[s]}
              {s === "mr" && (mode === "pat" ? " · PAT" : " · OAuth")}
            </label>
            <sub>
              {a
                ? a.Path.split(/[\\/]/).pop()
                : "Сначала экспортируй файл этой площадки"}
            </sub>
            {active && (
              <label>
                {s === "mr"
                  ? "ID проекта или короткое имя Modrinth"
                  : "Числовой ID проекта CurseForge"}
                <input
                  value={target[s]}
                  onChange={(e) => {
                    reset();
                    localStorage.setItem(prefix + s, e.target.value);
                    setTarget({ ...target, [s]: e.target.value });
                  }}
                />
              </label>
            )}
            {result && (
              <p role="status" className={result.ID ? "active" : "caution"}>
                {result.Message}
                {result.ID && " · ID " + result.ID}
              </p>
            )}
          </div>
        );
      })}
      {!!selected.length && (
        <>
          <div className="fields">
            <label>
              Название версии
              <input
                maxLength={64}
                value={title}
                onChange={(e) => {
                  reset();
                  rename(e.target.value);
                }}
              />
            </label>
            <label>
              Канал
              <select
                value={channel}
                onChange={(e) => {
                  reset();
                  setChannel(e.target.value);
                }}
              >
                {["release", "beta", "alpha"].map((c) => (
                  <option key={c}>{c}</option>
                ))}
              </select>
            </label>
          </div>
          <button
            onClick={() => {
              reset();
              fromNotes();
            }}
          >
            Вставить текст релиза RU + EN
          </button>
          <label>
            Описание изменений
            <textarea
              placeholder="Добавь описание или вставь подготовленный текст"
              value={notes}
              onChange={(e) => {
                reset();
                edit(e.target.value);
              }}
            />
          </label>
          <p>
            {artifacts[0].Version} · Minecraft {p.Game} · {p.Loader}
          </p>
          <details>
            <summary>Состав выпуска · {paths.length} файлов</summary>
            <div className="filelist">
              {paths.map((path) => (
                <sub key={path}>{path}</sub>
              ))}
            </div>
          </details>
          {pending.length > 0 && (
            <>
              {uncertain && (
                <label className="pick">
                  <input
                    type="checkbox"
                    checked={retry}
                    onChange={(e) => {
                      show(false);
                      allow(e.target.checked);
                    }}
                  />
                  Я проверил проекты с неизвестным результатом. Версия
                  отсутствует, можно повторить отправку.
                </label>
              )}
              <label className="pick">
                <input
                  type="checkbox"
                  checked={review}
                  onChange={(e) => show(e.target.checked)}
                />
                Подтверждаю публичный выпуск «{title}» ({channel}) в{" "}
                {pending
                  .map((s) => labels[s] + " / " + (target[s] || "…"))
                  .join(", ")}
                . Проверь состав и текст перед отправкой.
              </label>
              <button
                className="primary"
                disabled={
                  !review ||
                  !title.trim() ||
                  !notes.trim() ||
                  pending.some((s) => !target[s].trim()) ||
                  (uncertain && !retry)
                }
                onClick={() => run("Отправляю версии…", send)}
              >
                <Send />
                Опубликовать · {pending.length}
              </button>
            </>
          )}
        </>
      )}
    </section>
  );
}
