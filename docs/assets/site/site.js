// Custom elements start by themselves on every page, also when the theme changes pages without a reload.
{
  const cities = [
    { name: "Амстердам", land: "Нидерланды", ms: 48 },
    { name: "Хельсинки", land: "Финляндия", ms: 61 },
    { name: "Франкфурт", land: "Германия", ms: 74 },
  ];

  /** The main screen of the app with made-up servers. */
  class VpnDemo extends HTMLElement {
    connectedCallback() {
      if (this.win) return;
      const at = (name) => this.querySelector(`[data-${name}]`);
      this.win = this.querySelector(".win");
      this.parts = Object.fromEntries(["title", "note", "you", "city", "name", "about", "net", "tag", "power", "cities"].map((n) => [n, at(n)]));
      this.broken = at("break");
      this.bank = this.querySelector("input[data-bank]");
      this.broken.checked = false; // a browser remembers it after a reload
      this.bank.checked = true;
      this.on = true;
      this.chosen = null; // null is "Авто"
      this.now = cities[0];
      this.parts.power.onclick = () => {
        this.on = !this.on;
        this.look();
      };
      this.broken.onchange = () => this.look();
      this.bank.onchange = () => this.draw();
      this.parts.city.onclick = () => this.open(this.parts.cities.hidden);
      this.onkeydown = (e) => e.key === "Escape" && this.open(false);
      this.look(true);
    }

    disconnectedCallback() {
      clearTimeout(this.timer);
    }

    works(city) {
      return !(this.broken.checked && city === cities[0]);
    }

    /** Finds a city as the app does: the chosen one, or the first that answers. */
    look(atOnce) {
      clearTimeout(this.timer);
      const next = this.chosen ?? cities.find((c) => this.works(c));
      const lost = this.on && !this.works(this.now);
      if (!this.on) this.state = "off";
      else if (atOnce) this.state = "on";
      else {
        this.state = lost && this.now !== next ? "bad" : "wait";
        if (this.state === "wait") this.now = next;
        this.timer = setTimeout(
          () => {
            this.now = next;
            this.state = this.works(next) ? "on" : "bad";
            this.draw();
          },
          this.state === "bad" ? 1900 : 700,
        );
      }
      this.draw();
    }

    draw() {
      const { state, now, chosen, parts: part } = this;
      const moves = state === "bad" && now !== chosen;
      this.win.dataset.state = state;
      this.win.dataset.bank = this.bank.checked ? "yes" : "no";
      part.title.textContent = { on: "VPN включён", off: "VPN выключен", wait: "Подключаемся", bad: "Нет связи" }[state];
      part.note.textContent = moves
        ? "Ищем другой город. В жизни это занимает до минуты"
        : state === "bad"
          ? "Выбран только этот город. С «Авто» приложение нашло бы другой"
          : "";
      part.name.textContent = state === "off" && !chosen ? "Авто" : now.name;
      part.about.textContent =
        state === "off"
          ? chosen
            ? now.land
            : "Первый, кто отвечает"
          : state === "bad"
            ? "Не отвечает"
            : [chosen ? "" : "Авто", state === "on" ? `${now.ms} мс` : ""].filter(Boolean).join(" · ") || now.land;
      part.net.textContent = { on: `Сайты видят адрес: ${now.land}`, off: "Сайты видят ваш адрес" }[state] ?? "Ждём связи";
      part.tag.textContent = state === "off" ? "Всё напрямую" : this.bank.checked ? "Банки, госуслуги напрямую" : "Всё через VPN";
      part.power.textContent = state === "off" ? "Включить VPN" : "Выключить";
    }

    open(yes) {
      const { cities: list, city } = this.parts;
      const inside = list.contains(document.activeElement);
      list.hidden = !yes;
      city.setAttribute("aria-expanded", String(yes));
      if (!yes) {
        if (inside) city.focus();
        return;
      }
      list.replaceChildren(
        ...[null, ...cities].map((c) => {
          const row = document.createElement("button"), about = document.createElement("small");
          row.type = "button";
          row.setAttribute("aria-pressed", String(c === this.chosen));
          about.textContent = !c ? "Первый, кто отвечает" : this.works(c) ? `${c.ms} мс` : "не отвечает";
          if (c && !this.works(c)) about.className = "no";
          row.append(c?.name ?? "Авто", about);
          row.onclick = () => {
            this.chosen = c;
            this.open(false);
            if (this.on) this.now = c ?? cities.find((x) => this.works(x));
            else this.now = c ?? this.now;
            this.look();
          };
          return row;
        }),
      );
      list.querySelector('[aria-pressed="true"]').focus({ preventScroll: true });
    }
  }

  const system = (() => {
    const { userAgent: ua, maxTouchPoints } = navigator;
    if (/iPhone|iPad/.test(ua) || (/Mac/.test(ua) && maxTouchPoints > 1)) return null; // no app yet
    return [["android", "Android", /Android/], ["windows", "Windows", /Windows/], ["mac", "macOS", /Mac/], ["linux", "Linux", /Linux/]].find((s) => s[2].test(ua));
  })();

  /** The button that knows the system of the visitor, and the same system in the list below. */
  class OsName extends HTMLElement {
    connectedCallback() {
      if (!system) return;
      this.textContent = `Скачать для ${system[1]}`;
      requestAnimationFrame(() => {
        const file = document.querySelector(`.files [data-os="${system[0]}"]`);
        file?.classList.add("mine");
      });
    }
  }

  class CopyLine extends HTMLElement {
    connectedCallback() {
      if (this.button || !navigator.clipboard) return;
      this.button = document.createElement("button");
      this.button.type = "button";
      this.button.textContent = "Копировать";
      this.button.onclick = async () => {
        await navigator.clipboard.writeText(this.querySelector("code").textContent);
        this.button.textContent = "Готово";
        setTimeout(() => (this.button.textContent = "Копировать"), 1600);
      };
      this.append(this.button);
    }
  }

  /** The code on a television opens the page /tv/#…, and the app takes what stands after #. */
  class TvLink extends HTMLElement {
    connectedCallback() {
      const code = new URLSearchParams(location.hash.slice(1));
      const link = document.createElement("a");
      if (!code.get("c") || !code.get("k") || !code.get("a")) {
        this.textContent = "Откройте VPN Hub на телевизоре и наведите камеру телефона на код: он приведёт сюда.";
        return;
      }
      link.className = "md-button md-button--primary";
      link.href = `vpnhub://tv?${code}`;
      link.textContent = "Открыть приложение";
      this.replaceChildren(link);
    }
  }

  customElements.define("vpn-demo", VpnDemo);
  customElements.define("tv-link", TvLink);
  customElements.define("os-name", OsName);
  customElements.define("copy-line", CopyLine);
}
