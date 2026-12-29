import { useState } from "react";
import { Models, Translate } from "../wailsjs/go/main/App";
import type { library } from "../wailsjs/go/models";
import { Languages, Copy } from "lucide-react";

export function changes(p: library.Profile, en: boolean) {
  const lines: string[] = [];
  for (const [group, ru, eng] of [
    [p.Added, "Добавлено", "Added"],
    [p.Changed, "Обновлено", "Updated"],
    [p.Removed, "Удалено", "Removed"],
  ] as const) {
    for (const f of group ?? []) lines.push("- " + (en ? eng : ru) + " · " + f);
  }
  if (p.WorldChanged)
    lines.push(
      "- " + (en ? "Updated world" : "Обновлена карта") + " · " + p.World,
    );
  return lines.join("\n");
}
export function Notes({ p }: { p: library.Profile }) {
  const key = "notes:" + p.ID;
  const [ru, RU] = useState(localStorage.getItem(key + ":ru") ?? "");
  const [en, EN] = useState(localStorage.getItem(key + ":en") ?? "");
  const [models, list] = useState<string[]>([]);
  const [model, select] = useState("");
  const [busy, wait] = useState(false);
  const [msg, say] = useState("");
  function update(english: boolean, text: string) {
    localStorage.setItem(key + (english ? ":en" : ":ru"), text);
    if (english) EN(text);
    else RU(text);
    say("");
  }
  async function ai() {
    wait(true);
    say("");
    try {
      if (!model) {
        const names = await Models();
        list(names);
        select(names[0] ?? "");
        if (!names.length)
          say(
            "Локальная модель не найдена. Установите языковую модель в Ollama.",
          );
        return;
      }
      const result = await Translate(model, ru);
      update(true, result);
      say("Проверьте перевод перед использованием.");
    } catch (e) {
      say(String(e));
    } finally {
      wait(false);
    }
  }
  async function copy(both: boolean) {
    const text = [
      ru,
      changes(p, false),
      ...(both ? [en, changes(p, true)] : []),
    ]
      .filter(Boolean)
      .join("\n\n");
    try {
      await navigator.clipboard.writeText(text);
      say("Текст скопирован");
    } catch {
      say("Не удалось скопировать текст");
    }
  }
  return (
    <section>
      <p>
        Изменения с предыдущей проверки. Комментарии сохраняются в проекте до
        ручного редактирования.
      </p>
      <div className="columns">
        {[false, true].map((english) => (
          <label key={String(english)}>
            {english ? "English" : "Русский"}
            <textarea
              disabled={busy}
              placeholder={english ? "Release notes" : "Что изменилось в игре?"}
              value={english ? en : ru}
              onChange={(e) => update(english, e.target.value)}
            />
            <pre>
              {changes(p, english) ||
                (english ? "No file changes" : "Файлы не изменились")}
            </pre>
          </label>
        ))}
      </div>
      <div className="actions">
        {models.length > 0 && (
          <select
            aria-label="Модель Ollama"
            disabled={busy}
            value={model}
            onChange={(e) => select(e.target.value)}
          >
            {models.map((m) => (
              <option key={m}>{m}</option>
            ))}
          </select>
        )}
        <button disabled={busy || (!!model && !ru.trim())} onClick={ai}>
          <Languages />
          {busy
            ? "Обработка…"
            : !model
              ? "Найти модели Ollama"
              : en
                ? "Заменить английский перевод"
                : "Перевести комментарий"}
        </button>
      </div>
      <p role="status">
        {msg ||
          "Ollama получает только русский комментарий. Перевод требует проверки."}
      </p>
      <div className="actions">
        <button
          disabled={!ru && !changes(p, false)}
          onClick={() => copy(false)}
        >
          <Copy />
          RU
        </button>
        <button
          disabled={!ru && !en && !changes(p, false)}
          onClick={() => copy(true)}
        >
          <Copy />
          RU + EN
        </button>
      </div>
    </section>
  );
}
