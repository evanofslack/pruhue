// The audit log: Thea joins from "Boston" (Cloudflare's headers, faked), signs
// out and back in, and mistypes an address; Ursa, an admin elsewhere, finds
// where she connects from, her events and her requests, on a phone and a computer.
import { execFileSync } from "node:child_process";
import { URL, btn, check, finish, launch, open, shot, sideways, views } from "./lib.mjs";

const cloudflare = (ip, city, region) => ({
    "CF-Connecting-IP": ip,
    "CF-IPCountry": "US",
    "CF-Region": region,
    "CF-IPCity": city,
});

// person is a browser with its own passkey store, at an address
async function person(browser, context) {
    const p = await open(browser, context);
    const cdp = await p.context().newCDPSession(p);
    await cdp.send("WebAuthn.enable");
    await cdp.send("WebAuthn.addVirtualAuthenticator", {
        options: {
            protocol: "ctap2",
            transport: "internal",
            hasResidentKey: true,
            hasUserVerification: true,
            isUserVerified: true,
            automaticPresenceSimulation: true,
        },
    });
    return p;
}

const join = async (p, path, name) => {
    await p.goto(URL + path);
    await p.waitForSelector("input[autocomplete=given-name]");
    await p.fill("input[autocomplete=given-name]", name);
    await p.click(btn("Create passkey"));
    await p.waitForSelector("[aria-label=Account]");
};

const browser = await launch();
const home = "203.0.113.24";
const thea = await person(browser, {
    ...views.phone,
    extraHTTPHeaders: cloudflare(home, "Boston", "Massachusetts"),
});
await join(thea, "/join?code=back%20bay%20lights", "Thea");
const { id } = await (await thea.request.get(`${URL}/api/v1/me`)).json();
await thea.click("[aria-label=Account]");
await thea.click("text=Sign out");
await thea.waitForSelector("[aria-label=Account]", { state: "detached" });
await thea.goto(`${URL}/login`);
await thea.click(btn("Sign in with passkey"));
await thea.waitForSelector("[aria-label=Account]");
const secret = "never-kept-token";
await thea.request.get(`${URL}/api/v1/auth/invites/${secret}`);
await thea.request.get(`${URL}/api/v1/auth/invite/${secret}`);
await thea.request.get(`${URL}/api/v1/lightings?from=${secret}`);

const invite = execFileSync(process.env.BIN, ["invite", "-no-qr", "-admin"], { encoding: "utf8" });
const ursa = await person(browser, {
    ...views.phone,
    extraHTTPHeaders: cloudflare("198.51.100.8", "Portland", "Maine"),
});
await join(ursa, "/invite?" + invite.trim().split("\n").pop().split("?")[1], "Ursa");

check("a member can't read it", (await thea.request.get(`${URL}/api/v1/admin/audit/people`)).status() === 403);
await thea.goto(`${URL}/admin/audit`);
await thea.waitForSelector("text=Admins only.");

// requests are written every 5 seconds
const get = async (path) => (await ursa.request.get(`${URL}/api/v1/admin/audit/${path}`)).json();
let kept = [];
for (let i = 0; i < 40 && !kept.some((r) => r.status === 403); i++) {
    await ursa.waitForTimeout(500);
    kept = (await get(`requests?user=${id}&status=error`)).requests;
}
check("her refused request is there", kept.some((r) => r.status === 403));
check("no secret was kept", !JSON.stringify(await get(`requests?ip=${home}`)).includes(secret));

// from /admin to her page
await ursa.goto(`${URL}/admin`);
await ursa.click("a:has-text('Audit log')");
const row = ursa.locator('[aria-label="People"] li', { hasText: "Thea" });
await row.waitFor();
check("the list says where she is", (await row.textContent()).includes("Boston, Massachusetts"));
await shot(ursa, "audit-people-phone");
await row.locator("a").click();
await ursa.waitForSelector("h2:text-is('Thea')");
const part = (name) => ursa.locator(`section[aria-label="${name}"]`);
check("her place", (await part("Places").textContent()).includes("Boston, Massachusetts"));
check("her address", (await part("Addresses").textContent()).includes(home));
check("one visit", (await part("Visits").locator("li").count()) === 1);
check("it says places are a guess", await ursa.locator("text=iCloud Private Relay").isVisible());
check("the detail fits a phone", !(await sideways(ursa)));
await shot(ursa, "audit-person-phone");

// her events
await ursa.click("text=Their events");
const events = ursa.locator('ul[aria-label="Events"] li');
await events.first().waitFor();
const texts = await events.allTextContents();
check("signed up, out and in", texts.length === 3, texts.join(" | "));
check("newest first", texts[0].includes("Thea signed in · Boston"));
check("with how she joined", texts[2].includes("Thea signed up with the family code, into family"));
check("events fit a phone", !(await sideways(ursa)));
await shot(ursa, "audit-events-phone");
await ursa.getByRole("combobox", { name: "Kind" }).click();
await ursa.getByRole("option", { name: "Signed out", exact: true }).click();
await ursa.waitForURL(/kind=signed_out/);
await ursa.waitForFunction(() => document.querySelectorAll('ul[aria-label="Events"] li').length === 1);
check("the kind filter keeps the person", ursa.url().includes(`user=${id}`));

// her requests, on a computer
await ursa.setViewportSize({ width: 1280, height: 800 });
await ursa.goto(`${URL}/admin/audit?tab=requests&user=${id}`);
const requests = ursa.locator('ul[aria-label="Requests"] li');
await requests.first().waitFor();
check("only hers", (await requests.allTextContents()).every((t) => t.includes("Thea") && t.includes(home)));
await shot(ursa, "audit-requests");
await ursa.getByRole("switch", { name: "Errors only" }).click({ force: true });
await ursa.waitForURL(/status=error/);
await requests.filter({ hasText: "403" }).first().waitFor();
await ursa.waitForLoadState("networkidle");
check(
    "errors only",
    (await requests.allTextContents()).every((t) => /[45]\d\d/.test(t)),
);
await ursa.goto(`${URL}/admin/audit?tab=requests`);
await ursa.getByRole("textbox", { name: "Address" }).fill(home);
await ursa.keyboard.press("Enter");
await ursa.waitForURL(/ip=203/);
await requests.filter({ hasText: "Signed out" }).first().waitFor();
check("an address shows her signed out too", (await requests.filter({ hasText: "Thea" }).count()) > 0);
check("the table fits a computer", !(await sideways(ursa)));
await ursa.setViewportSize({ width: 390, height: 844 });
check("and a phone, stacked", !(await sideways(ursa)));
await shot(ursa, "audit-requests-phone");
check("no page errors", ursa.errors.length === 0, ursa.errors.join("; "));

await browser.close();
finish();
