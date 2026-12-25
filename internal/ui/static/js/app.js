// Always loaded. A page restored from the back/forward cache shows stale
// state (e.g. an entry read since is still listed), so reload it.
addEventListener("pageshow", (event) => {
    if (event.persisted) location.reload();
});

// "Read page" and "Read all" post in the background, then load the next page
// in place of the current history entry: a normal submit would add an entry,
// and "back" would return to the list as it was before it was marked read.
// "Read page" loads the same list again, "Read all" on a feed or category goes
// up to its data-redirect list (the server's redirect target). Not history.back():
// after "Go to top" the previous entry is this same list. Unlike reload(), this
// starts at the top (the bottom nav's "Read page" would otherwise land at the
// bottom of the next page); the hash is dropped so a "#top" URL is fetched
// again instead of only scrolled. A server error is shown, not silently
// re-posted (a retry after a 5s lock timeout hid slow writes for 10s+); only a
// network failure falls back to a normal submit, which shows the browser's error.
addEventListener("submit", (event) => {
    const form = event.target;
    if (!form.matches('form[action$="/mark-all-as-read"], nav:is([aria-label="Page actions"], [aria-label="Bottom page actions"]) form[action$="/entry/status"]')) return;
    event.preventDefault();
    const next = new URL(form.dataset.redirect || location.href, location.href);
    next.hash = "";
    fetch(form.action, { method: "POST", body: new URLSearchParams(new FormData(form)), redirect: "manual" })
        .then((res) => (res.type === "opaqueredirect" ? location.replace(next) : alert(`Request failed: ${res.status} ${res.statusText}`)), () => form.submit());
});

// Long-press the blank part of an entry list item (not a link): the item is
// covered by two halves (data-mark, see base.css), "▼ Read all below"
// on the left and "▲ Read all above" on the right. Tapping a half marks
// the unread entries listed on that side as read, in place and without
// confirmation; scrolling or a tap elsewhere disarms it.
if (!document.querySelector("main > article > section")) {
    const statusURL = new URL("../../entry/status", document.currentScript.src);
    let timer = 0, start = null, armed = null, fresh = false;
    const items = () => [...document.querySelectorAll("main > article[data-status]")];
    const unread = (list) => list.filter((a) => a.dataset.status === "unread");
    const unreadAround = (article) => {
        const all = items(), i = all.indexOf(article);
        return { above: unread(all.slice(0, i)), below: unread(all.slice(i + 1)) };
    };
    const disarm = () => { clearTimeout(timer); delete armed?.dataset.mark; armed = null; };
    addEventListener("touchstart", (event) => {
        const article = event.target.closest("main > article[data-status]");
        if (article && article === armed) return;
        disarm();
        if (!article || event.target.closest("a, button") || event.touches.length !== 1) return;
        start = event.touches[0];
        timer = setTimeout(() => {
            const { above, below } = unreadAround(article);
            const sides = [above.length && "above", below.length && "below"].filter(Boolean);
            if (!sides.length) return;
            armed = article;
            armed.dataset.mark = sides.join(" ");
            fresh = true;
        }, 500);
    }, { passive: true });
    addEventListener("touchmove", (event) => {
        const t = event.touches[0];
        if (start && Math.hypot(t.clientX - start.clientX, t.clientY - start.clientY) > 10) clearTimeout(timer);
    }, { passive: true });
    // The release of the arming press must not count as the confirming tap.
    addEventListener("touchend", (event) => {
        clearTimeout(timer);
        if (fresh) event.preventDefault();
        fresh = false;
    });
    addEventListener("touchcancel", () => { clearTimeout(timer); fresh = false; }, { passive: true });
    addEventListener("scroll", disarm, { passive: true });
    // Android opens its own menu or a text selection on a long press.
    addEventListener("contextmenu", (event) => {
        if (event.target.closest("main > article[data-status]") && !event.target.closest("a")) event.preventDefault();
    });
    // A tap anywhere on the armed item (its title link included) marks the
    // unread entries below it (left half) or above it (right half).
    addEventListener("click", async (event) => {
        if (!armed || !armed.contains(event.target)) return;
        event.preventDefault();
        const rect = armed.getBoundingClientRect();
        const list = unreadAround(armed)[event.clientX < rect.left + rect.width / 2 ? "below" : "above"];
        disarm();
        if (!list.length) return;
        const body = new URLSearchParams(list.map((a) => ["id", a.dataset.id]));
        body.append("status", "read");
        const res = await fetch(statusURL, { method: "POST", body, redirect: "manual" });
        if (res.type === "opaqueredirect" || res.ok) for (const a of list) a.dataset.status = "read";
    });
}
