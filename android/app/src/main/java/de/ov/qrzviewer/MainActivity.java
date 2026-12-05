package de.ov.qrzviewer;

import android.app.*;
import android.content.*;
import android.net.Uri;
import android.net.wifi.WifiManager;
import android.os.Build;
import android.os.Bundle;
import android.view.ViewGroup;
import android.view.WindowManager;
import android.webkit.*;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.*;
import java.util.concurrent.*;
import org.json.*;

public class MainActivity extends Activity {
    private static final String HOST = "appassets.invalid", START = "https://" + HOST + "/index.html";
    private WebView web;
    private SharedPreferences prefs;
    private final Core.Qrz qrz = new Core.Qrz("https://xmldata.qrz.com/xml/current/");
    private final ExecutorService pool = Executors.newCachedThreadPool();
    private final Semaphore tileSlots = new Semaphore(2);

    // UDP
    private DatagramSocket socket;
    private WifiManager.MulticastLock lock;
    private JSONObject udpState = new JSONObject();
    private String lastCall = "";
    private long lastAt;
    private final Forwarder forwarder = new Forwarder();

    // MQTT: ein Sender nacheinander; hängt der Server, werden weitere Meldungen verworfen.
    private final ThreadPoolExecutor mqttPool = new ThreadPoolExecutor(1, 1, 0, TimeUnit.SECONDS,
        new ArrayBlockingQueue<>(32), new ThreadPoolExecutor.DiscardPolicy());
    private final Map<String, Cached> lookups = new ConcurrentHashMap<>();

    private static final class Cached {
        final Core.Response r;
        final long at = System.currentTimeMillis();
        Cached(Core.Response r) { this.r = r; }
    }

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        prefs = getSharedPreferences("settings", MODE_PRIVATE);
        web = new WebView(this);
        web.setFitsSystemWindows(true);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setMixedContentMode(WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE);
        web.addJavascriptInterface(new Bridge(), "Android");
        web.setWebViewClient(new WebViewClient() {
            @Override public WebResourceResponse shouldInterceptRequest(WebView v, WebResourceRequest r) {
                Uri u = r.getUrl();
                return HOST.equals(u.getHost()) ? local(u.getPath()) : null;
            }
            // Alles außerhalb der App (auch Links aus der Bio) nicht hier laden.
            @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                // Ab Android 7: Links nur nach einem Antippen öffnen.
                return leave(r.getUrl(), Build.VERSION.SDK_INT < 24 || r.hasGesture());
            }
            @SuppressWarnings("deprecation")
            @Override public boolean shouldOverrideUrlLoading(WebView v, String url) { // bis Android 6
                return leave(Uri.parse(url), true);
            }
        });
        setContentView(web);
        applyScreenOn();
        web.loadUrl(START);
    }

    private boolean leave(Uri u, boolean tapped) {
        if (HOST.equals(u.getHost())) {
            if ("/bnetza".equals(u.getPath())) showBNetzA(u.getQueryParameter("call"));
            return true;
        }
        String scheme = u.getScheme();
        if (tapped && ("http".equals(scheme) || "https".equals(scheme) || "mailto".equals(scheme))) {
            try { startActivity(new Intent(Intent.ACTION_VIEW, u)); } catch (ActivityNotFoundException ignored) { }
        }
        return true;
    }

    @Override protected void onResume() { super.onResume(); startUdp(); }
    @Override protected void onPause() { stopUdp(); super.onPause(); }
    @Override protected void onDestroy() { pool.shutdownNow(); mqttPool.shutdownNow(); forwarder.close(); web.destroy(); super.onDestroy(); }

    /** Wirkt nur, solange die App sichtbar ist; braucht keine Berechtigung. */
    private void applyScreenOn() {
        boolean on = prefs.getBoolean("keepScreenOn", false);
        web.setKeepScreenOn(on);
        if (on) getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        else getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
    }

    // ---------- lokale Dateien und Kartenkacheln ----------
    private WebResourceResponse local(String path) {
        try {
            if (path.startsWith("/tile/")) return tile(path.substring(6));
            String name = path.substring(1);
            if (!name.matches("[a-z]+\\.(html|js|css|svg)")) return notFound();
            String type = name.endsWith("html") ? "text/html" : name.endsWith("js") ? "text/javascript"
                : name.endsWith("css") ? "text/css" : "image/svg+xml";
            return new WebResourceResponse(type, "utf-8", getAssets().open(name));
        } catch (Exception e) {
            return notFound();
        }
    }

    private static WebResourceResponse notFound() {
        return new WebResourceResponse("text/plain", "utf-8", 404, "Not Found", null, new ByteArrayInputStream(new byte[0]));
    }

    private WebResourceResponse tile(String spec) throws Exception {
        if (!spec.matches("\\d{1,2}/\\d{1,6}/\\d{1,6}\\.png")) return notFound();
        File dir = new File(getCacheDir(), "tiles"), file = new File(dir, spec.replace('/', '_'));
        boolean fresh = file.exists() && System.currentTimeMillis() - file.lastModified() < 7L * 86400000;
        if (!fresh) {
            tileSlots.acquire();
            try {
                byte[] b = Core.http("https://tile.openstreetmap.org/" + spec, null, Core.AGENT + " (Android callsign viewer)");
                dir.mkdirs();
                try (OutputStream o = new FileOutputStream(file)) { o.write(b); }
            } catch (IOException e) {
                if (!file.exists()) return notFound();
            } finally {
                tileSlots.release();
            }
        }
        return new WebResourceResponse("image/png", null, new FileInputStream(file));
    }

    // ---------- Zugangsdaten ----------
    private void applyCredentials() throws Exception {
        String enc = prefs.getString("password", "");
        qrz.credentials(prefs.getString("username", ""), enc.isEmpty() ? "" : Vault.decrypt(this, enc));
    }

    // ---------- Schnittstelle zur Oberfläche ----------
    private static class Fail extends Exception {
        final int status;
        Fail(int status, String m) { super(m); this.status = status; }
    }

    private class Bridge {
        @JavascriptInterface public void request(int id, String method, String path, String body) {
            pool.execute(() -> {
                int status = 200;
                JSONObject out;
                try {
                    out = handle(method, Uri.parse("https://" + HOST + "/" + path), body);
                } catch (Exception e) {
                    status = e instanceof Fail ? ((Fail) e).status : 502;
                    out = new JSONObject();
                    String m = e instanceof UnknownHostException ? "Keine Internetverbindung." : e.getMessage();
                    try { out.put("error", m == null ? e.toString() : m); } catch (JSONException ignored) { }
                }
                js("__reply(" + id + "," + status + "," + out + ")");
            });
        }

        @JavascriptInterface public void ready() { publish(udpState); }

        /** Freitextsuche auf der Webseite von QRZ.com, im Browser des Handys. */
        @JavascriptInterface public void search(String query, String mode) {
            if (query == null || query.length() > 100 || !("name".equals(mode) || "bio".equals(mode))) return;
            Uri u = Uri.parse("https://www.qrz.com/db").buildUpon()
                .appendQueryParameter("query", query).appendQueryParameter("mode", mode).build();
            runOnUiThread(() -> {
                try { startActivity(new Intent(Intent.ACTION_VIEW, u)); } catch (ActivityNotFoundException ignored) { }
            });
        }
    }

    private void js(String code) {
        runOnUiThread(() -> { if (!isDestroyed()) web.evaluateJavascript(code, null); });
    }

    private void publish(JSONObject o) { js("window.__event && __event(" + o + ")"); }

    private JSONObject handle(String method, Uri u, String body) throws Exception {
        switch (u.getPath()) {
            case "/api/settings":
                if ("POST".equals(method)) save(new JSONObject(body));
                return settings();
            case "/api/udp":
                prefs.edit().putBoolean("udpEnabled", new JSONObject(body).getBoolean("enabled")).apply();
                runOnUiThread(() -> { stopUdp(); startUdp(); });
                return settings();
            case "/api/history/clear":
                if (!"POST".equals(method)) throw new Fail(405, "Nicht erlaubt");
                clearHistory();
                return settings();
            case "/api/test": {
                applyCredentials();
                return new JSONObject().put("session", new JSONObject(qrz.login()));
            }
            case "/api/lookup": return lookup(u.getQueryParameter("call"));
            case "/api/bnetza": {
                String call = u.getQueryParameter("call");
                if (call == null || !call.matches("D[A-R]\\d{1,4}[A-Z]{1,7}")) throw new Fail(400, "Kein deutsches Rufzeichen");
                try {
                    Map<String, String> entry = Core.bnetzaCheck(Core.BNETZA, call);
                    JSONObject o = new JSONObject().put("status", entry != null ? "found" : "notfound");
                    if (entry != null) o.put("entry", new JSONObject(entry)).put("history", addHistory(call));
                    return o;
                } catch (Exception e) {
                    return new JSONObject().put("status", "unknown").put("error", String.valueOf(e.getMessage()));
                }
            }
            case "/api/wildcard": return wildcard(u.getQueryParameter("q"));
            case "/api/mqtt/test": {
                try {
                    Core.Mqtt c = mqttSettings();
                    Core.Qso q = Core.datagram(PROBE, PROBE.length);
                    q.call = "TEST";
                    Core.mqttPublish(c, c.topic + "/test", Core.message(q, 0));
                    return new JSONObject().put("topic", c.topic + "/test");
                } catch (Exception e) {
                    throw new Fail(502, e.getMessage());
                }
            }
            case "/api/update": {
                Core.Update up = Core.checkUpdate("https://api.github.com", updateRepo());
                return new JSONObject().put("current", Core.VERSION).put("latest", up.latest).put("newer", up.newer).put("url", up.url);
            }
            default: throw new Fail(404, "Unbekannte Anfrage");
        }
    }

    private static final byte[] PROBE = "<call:6>DL0ABC <freq:6>14.074 <mode:3>FT8 <eor>".getBytes();

    private Core.Mqtt mqttSettings() throws Exception {
        Core.Mqtt c = new Core.Mqtt();
        c.host = prefs.getString("mqttHost", "");
        c.port = prefs.getInt("mqttPort", 1883);
        c.tls = prefs.getBoolean("mqttTLS", false);
        c.user = prefs.getString("mqttUser", "");
        c.topic = prefs.getString("mqttTopic", "qrzviewer/qso");
        String enc = prefs.getString("mqttPass", "");
        if (!enc.isEmpty()) {
            try { c.pass = Vault.decrypt(this, enc); }
            catch (Exception e) { throw new Exception("Das MQTT-Passwort kann nicht entschlüsselt werden. Bitte neu eingeben."); }
        }
        return c;
    }

    private void sendMqtt(Core.Qso q) {
        if (!prefs.getBoolean("mqttEnabled", false)) return;
        mqttPool.execute(() -> {
            try {
                Core.Mqtt c = mqttSettings();
                Integer distance = Core.stationDistance(prefs.getString("locator", ""), q.grid, () -> stationData(q.call));
                Core.mqttPublish(c, c.topic, Core.message(q, distance));
                info("MQTT: " + q.call + " gesendet", false);
            } catch (Exception e) {
                info(String.valueOf(e.getMessage()), true);
            }
        });
    }

    private void info(String text, boolean error) {
        try {
            publish(new JSONObject().put("type", "info").put("text", text).put("error", error));
        } catch (JSONException ignored) { }
    }

    /** QRZ-Abfrage; die Antwort wird für die MQTT-Entfernung zehn Minuten gemerkt. */
    private Core.Response qrzLookup(String call) throws Exception {
        Core.Response found = qrz.lookup(call);
        if (lookups.size() > 200) lookups.clear();
        lookups.put(call, new Cached(found));
        return found;
    }

    private Map<String, String> stationData(String call) {
        String base = baseCall(call);
        for (String c : base.equals(call) ? new String[]{call} : new String[]{call, base}) {
            Cached known = lookups.get(c);
            if (known != null && System.currentTimeMillis() - known.at < 600000) return known.r.callsign;
            try {
                applyCredentials();
                return qrzLookup(c).callsign;
            } catch (Core.NotFound e) {
                // mit dem Grundrufzeichen erneut versuchen
            } catch (Exception e) {
                return null;
            }
        }
        return null;
    }

    private static String baseCall(String call) {
        String base = "";
        for (String p : call.split("/")) if (p.length() > base.length()) base = p;
        return base.length() < 3 ? call : base;
    }

    /** Leeres Feld bedeutet: das voreingestellte Repository. */
    private String updateRepo() {
        String repo = prefs.getString("updateRepo", "");
        return repo.isEmpty() ? Core.DEFAULT_REPO : repo;
    }

    private JSONObject settings() throws Exception {
        JSONArray ips = new JSONArray();
        for (String[] a : Core.ownIps()) ips.put(new JSONObject().put("ip", a[0]).put("name", a[1]));
        return new JSONObject()
            .put("ips", ips)
            .put("version", Core.VERSION)
            .put("fwdEnabled", prefs.getBoolean("fwdEnabled", false))
            .put("fwdAddr", prefs.getString("fwdAddr", "127.0.0.1"))
            .put("fwdPort", prefs.getInt("fwdPort", 2334))
            .put("mqttEnabled", prefs.getBoolean("mqttEnabled", false))
            .put("mqttHost", prefs.getString("mqttHost", ""))
            .put("mqttPort", prefs.getInt("mqttPort", 1883))
            .put("mqttTLS", prefs.getBoolean("mqttTLS", false))
            .put("mqttUser", prefs.getString("mqttUser", ""))
            .put("mqttHasPassword", !prefs.getString("mqttPass", "").isEmpty())
            .put("mqttTopic", prefs.getString("mqttTopic", "qrzviewer/qso"))
            .put("updateRepo", updateRepo())
            .put("updateOnStart", prefs.getBoolean("updateOnStart", true))
            .put("username", prefs.getString("username", ""))
            .put("hasPassword", !prefs.getString("password", "").isEmpty())
            .put("locator", prefs.getString("locator", ""))
            .put("history", new JSONArray(prefs.getString("history", "[]")))
            .put("theme", prefs.getString("theme", "system"))
            .put("udpEnabled", prefs.getBoolean("udpEnabled", false))
            .put("udpAddr", prefs.getString("udpAddr", "0.0.0.0"))
            .put("udpPort", prefs.getInt("udpPort", 2333))
            .put("keepScreenOn", prefs.getBoolean("keepScreenOn", false));
    }

    private static final String IPV4 = "((25[0-5]|2[0-4]\\d|1?\\d?\\d)\\.){3}(25[0-5]|2[0-4]\\d|1?\\d?\\d)";

    private void save(JSONObject in) throws Exception {
        String locator = in.optString("locator").trim().toUpperCase(Locale.ROOT);
        if (!locator.isEmpty() && !locator.matches("[A-R]{2}\\d{2}([A-X]{2}(\\d{2})?)?"))
            throw new Fail(400, "Der Locator ist ungültig (Beispiel: JO31LK).");
        String addr = in.optString("udpAddr").trim();
        if (!addr.matches(IPV4))
            throw new Fail(400, "Die UDP-Adresse ist ungültig (Beispiele: 0.0.0.0, 224.0.0.1).");
        int port = in.optInt("udpPort");
        if (port < 1024 || port > 65535) throw new Fail(400, "Der UDP-Port muss zwischen 1024 und 65535 liegen.");
        boolean fwdOn = in.optBoolean("fwdEnabled"), mqttOn = in.optBoolean("mqttEnabled");
        String fwdAddr = in.optString("fwdAddr").trim();
        int fwdPort = in.optInt("fwdPort");
        if (fwdOn) {
            if (!fwdAddr.matches(IPV4) || fwdAddr.equals("0.0.0.0"))
                throw new Fail(400, "Die Adresse der UDP-Weiterleitung ist ungültig (Beispiel: 192.168.1.20).");
            if (fwdPort < 1 || fwdPort > 65535) throw new Fail(400, "Der Port der UDP-Weiterleitung muss zwischen 1 und 65535 liegen.");
            if (Core.forwardLoops(addr, port, fwdAddr, fwdPort))
                throw new Fail(400, "Die Weiterleitung zeigt auf den eigenen Empfang. Bitte einen anderen Port wählen.");
        }
        String host = in.optString("mqttHost").trim(), mqttUser = in.optString("mqttUser").trim(),
            topic = in.optString("mqttTopic").trim(), mqttPass = in.optString("mqttPassword");
        int mqttPort = in.optInt("mqttPort");
        if (topic.isEmpty()) topic = "qrzviewer/qso";
        if (mqttPort == 0) mqttPort = 1883;
        if (mqttOn && !host.matches("[A-Za-z0-9._-]{1,253}"))
            throw new Fail(400, "Bitte als MQTT-Server nur den Namen oder die IP-Adresse eintragen.");
        if (mqttPort < 1 || mqttPort > 65535) throw new Fail(400, "Der MQTT-Port muss zwischen 1 und 65535 liegen.");
        if (topic.length() > 200 || topic.contains("+") || topic.contains("#") || topic.indexOf(0) >= 0)
            throw new Fail(400, "Das MQTT-Topic darf weder + noch # enthalten.");
        if (mqttUser.length() > 200 || mqttPass.length() > 500) throw new Fail(400, "MQTT-Benutzername oder -Passwort ist zu lang.");
        String repo = Core.cleanRepo(in.optString("updateRepo"));
        if (!repo.isEmpty() && !Core.validRepo(repo)) throw new Fail(400, "Das GitHub-Repository bitte in der Form name/projekt eintragen.");
        SharedPreferences.Editor e = prefs.edit();
        // Neuer MQTT-Benutzer oder Server ohne neues Passwort: altes nicht weiterverwenden.
        if (!mqttUser.equals(prefs.getString("mqttUser", "")) || !host.equals(prefs.getString("mqttHost", ""))) e.remove("mqttPass");
        if (!mqttPass.isEmpty()) e.putString("mqttPass", Vault.encrypt(this, mqttPass));
        e.putBoolean("fwdEnabled", fwdOn).putString("fwdAddr", fwdAddr).putInt("fwdPort", fwdPort)
            .putBoolean("mqttEnabled", mqttOn).putString("mqttHost", host).putInt("mqttPort", mqttPort)
            .putBoolean("mqttTLS", in.optBoolean("mqttTLS")).putString("mqttUser", mqttUser).putString("mqttTopic", topic)
            .putString("updateRepo", repo).putBoolean("updateOnStart", in.optBoolean("updateOnStart"));
        if (in.optBoolean("delete")) {
            e.remove("username").remove("password");
        } else {
            String user = in.optString("username").trim(), pass = in.optString("password");
            if (!user.equalsIgnoreCase(prefs.getString("username", ""))) e.remove("password");
            e.putString("username", user);
            if (!pass.isEmpty()) e.putString("password", Vault.encrypt(this, pass));
        }
        e.putString("locator", locator).putString("theme", in.optString("theme", "system"))
            .putString("udpAddr", addr).putInt("udpPort", port)
            .putBoolean("keepScreenOn", in.optBoolean("keepScreenOn")).commit();
        runOnUiThread(() -> { applyScreenOn(); stopUdp(); startUdp(); });
    }

    private synchronized JSONArray addHistory(String call) throws JSONException {
        JSONArray old = new JSONArray(prefs.getString("history", "[]")), h = new JSONArray().put(call);
        for (int i = 0; i < old.length() && h.length() < 12; i++)
            if (!old.getString(i).equals(call)) h.put(old.getString(i));
        prefs.edit().putString("history", h.toString()).apply();
        return h;
    }

    private synchronized void clearHistory() {
        prefs.edit().remove("history").commit();
    }


    /** Wildcard-Suche: Kandidaten aus dem Verzeichnis der Bundesnetzagentur, Abgleich mit QRZ.com. */
    private JSONObject wildcard(String q) throws Exception {
        String p;
        try { p = Core.wildNormalize(q); } catch (Exception e) { throw new Fail(400, e.getMessage()); }
        Core.WildResult res;
        try { res = Core.bnetzaSearch(Core.BNETZA, p); } catch (Exception e) { throw new Fail(502, String.valueOf(e.getMessage())); }
        int total = res.rows.size();
        List<Map<String, String>> rows = res.rows.subList(0, Math.min(total, Core.WILD_MAX_RESULTS));
        boolean ready = true;
        try { applyCredentials(); } catch (Exception e) { ready = false; }
        final boolean useQrz = ready;
        List<JSONObject> out = new ArrayList<>();
        for (Map<String, String> r : rows) out.add(new JSONObject(r).put("qrz", useQrz ? "skipped" : "unknown"));
        int checks = useQrz ? Math.min(out.size(), Core.WILD_QRZ_CHECKS) : 0;
        java.util.concurrent.ExecutorService ex = java.util.concurrent.Executors.newFixedThreadPool(3);
        try {
            List<java.util.concurrent.Future<?>> fs = new ArrayList<>();
            for (int i = 0; i < checks; i++) {
                final JSONObject o = out.get(i);
                fs.add(ex.submit(() -> {
                    try {
                        Map<String, String> d = qrzLookup(o.optString("call")).callsign;
                        o.put("qrz", "found").put("qrzName", ((Core.get(d, "fname") + " " + Core.get(d, "name")).trim()));
                        StringBuilder place = new StringBuilder(Core.get(d, "addr2"));
                        if (!Core.get(d, "country").isEmpty()) place.append(place.length() > 0 ? ", " : "").append(Core.get(d, "country"));
                        if (place.length() > 0) o.put("qrzPlace", place.toString());
                    } catch (Core.NotFound e) {
                        try { o.put("qrz", "missing"); } catch (JSONException ignored) { }
                    } catch (Exception e) {
                        try { o.put("qrz", "unknown"); } catch (JSONException ignored) { }
                    }
                    return null;
                }));
            }
            for (java.util.concurrent.Future<?> f : fs) f.get();
        } finally {
            ex.shutdown();
        }
        JSONArray arr = new JSONArray();
        for (JSONObject o : out) arr.put(o);
        return new JSONObject().put("pattern", p).put("results", arr).put("total", total)
            .put("failed", res.failed).put("incomplete", res.incomplete).put("qrzReady", useQrz).put("qrzChecked", checks);
    }

    private JSONObject lookup(String call) throws Exception {
        call = call == null ? "" : call.trim().toUpperCase(Locale.ROOT);
        if (!call.matches("[A-Z0-9/-]{3,20}")) throw new Fail(400, "Bitte ein gültiges Rufzeichen eingeben.");
        applyCredentials();
        JSONArray notes = new JSONArray();
        Core.Response r;
        try {
            try {
                r = qrzLookup(call);
            } catch (Core.NotFound e) {
                String base = baseCall(call);
                if (base.equals(call)) throw e;
                r = qrzLookup(base);
                notes.put(call + " ist nicht eingetragen. Angezeigt wird " + base + ".");
            }
        } catch (Core.NotFound e) {
            throw new Fail(404, call + " wurde bei QRZ.com nicht gefunden.");
        }
        if (r.session.containsKey("Message")) notes.put("Hinweis von QRZ.com: " + r.session.get("Message"));
        if ("non-subscriber".equalsIgnoreCase(r.session.get("SubExp")))
            notes.put("Dein QRZ-Konto hat kein XML-Abonnement. QRZ liefert deshalb nur einen Teil der Daten.");
        String found = r.callsign.get("call"), bio = "", bioError = "";
        if (Core.get(r.callsign, "bio").matches("[1-9]\\d*|http.*")) {
            try { bio = qrz.bio(found); } catch (Exception e) { bioError = String.valueOf(e.getMessage()); }
        }
        return new JSONObject().put("data", new JSONObject(r.callsign)).put("session", new JSONObject(r.session))
            .put("notes", notes).put("history", addHistory(found.toUpperCase(Locale.ROOT)))
            .put("bio", Core.bioDocument(bio)).put("bioError", bioError);
    }

    private static final String BNETZA_HOST = "ans.bundesnetzagentur.de";

    /**
     * Öffnet die echte Suchseite und sucht dort selbst. Ein selbst zusammengebautes
     * Formular lehnt die Seite mit "Diese Eingabe ist nicht erlaubt!" ab.
     */
    private void showBNetzA(String call) {
        if (call == null || !call.matches("D[A-R]\\d{1,4}[A-Z]{1,7}")) return; // darf so ins Skript
        if (isFinishing()) return;
        WebView page = new WebView(this);
        WebSettings s = page.getSettings();
        s.setJavaScriptEnabled(true); // ohne Schnittstelle zur App
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setBuiltInZoomControls(true);
        s.setDisplayZoomControls(false);
        s.setUseWideViewPort(true);
        s.setLoadWithOverviewMode(true);
        page.setWebViewClient(new WebViewClient() {
            private boolean searched;
            @Override public void onPageFinished(WebView v, String url) {
                if (searched || url == null || !BNETZA_HOST.equals(Uri.parse(url).getHost())) return;
                searched = true;
                v.evaluateJavascript("(function(){var t=document.getElementById('Text1'),"
                    + "b=document.getElementById('Bt_Suche');if(t&&b){t.value='" + call + "';b.click();}})()", null);
            }
            @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                return !BNETZA_HOST.equals(r.getUrl().getHost());
            }
            @SuppressWarnings("deprecation")
            @Override public boolean shouldOverrideUrlLoading(WebView v, String url) {
                return !BNETZA_HOST.equals(Uri.parse(url).getHost());
            }
        });
        Dialog d = new Dialog(this, android.R.style.Theme_DeviceDefault_Light_NoActionBar);
        page.setKeepScreenOn(prefs.getBoolean("keepScreenOn", false));
        d.setContentView(page, new ViewGroup.LayoutParams(-1, -1));
        d.setOnDismissListener(x -> page.destroy());
        page.loadUrl(Core.BNETZA);
        d.show();
    }

    // ---------- UDP (nur solange die App im Vordergrund ist) ----------
    private void setUdpState(boolean enabled, boolean listening, boolean error, String text) {
        try {
            udpState = new JSONObject().put("type", "status").put("enabled", enabled)
                .put("listening", listening).put("error", error).put("text", text);
        } catch (JSONException ignored) { }
        publish(udpState);
    }

    private void startUdp() {
        if (socket != null) return;
        if (!prefs.getBoolean("udpEnabled", false)) { setUdpState(false, false, false, "aus"); return; }
        forwarder.configure(prefs.getBoolean("fwdEnabled", false), prefs.getString("fwdAddr", ""), prefs.getInt("fwdPort", 0));
        String addr = prefs.getString("udpAddr", "0.0.0.0");
        int port = prefs.getInt("udpPort", 2333);
        try {
            InetAddress ip = InetAddress.getByName(addr); // nur Ziffern, keine Namensauflösung
            // Ohne Sperre filtern manche Geräte Multicast und Broadcast im WLAN aus.
            lock = ((WifiManager) getApplicationContext().getSystemService(WIFI_SERVICE)).createMulticastLock("qrz");
            lock.acquire();
            if (ip.isMulticastAddress()) {
                MulticastSocket m = new MulticastSocket(port);
                socket = m;
                m.joinGroup(ip);
            } else {
                socket = new DatagramSocket(new InetSocketAddress(ip, port));
            }
        } catch (IOException e) {
            stopUdp();
            setUdpState(true, false, true, addr + ":" + port + " kann nicht geöffnet werden (" + e.getMessage() + ")");
            return;
        }
        setUdpState(true, true, false, "lauscht auf " + addr + ":" + port);
        final DatagramSocket s = socket;
        new Thread(() -> {
            byte[] buf = new byte[65536];
            while (!s.isClosed()) {
                try {
                    DatagramPacket p = new DatagramPacket(buf, buf.length);
                    s.receive(p);
                    try {
                        forwarder.send(buf, p.getLength(), p.getAddress(), p.getPort());
                    } catch (IOException e) {
                        info("UDP-Weiterleitung fehlgeschlagen: " + e.getMessage(), true);
                    }
                    Core.Qso q = Core.datagram(buf, p.getLength());
                    if (q == null) continue;
                    long now = System.currentTimeMillis();
                    boolean dup = q.call.equals(lastCall) && now - lastAt < 10000;
                    lastCall = q.call;
                    lastAt = now;
                    if (!dup) {
                        publish(new JSONObject().put("type", "call").put("call", q.call).put("source", q.source));
                        sendMqtt(q);
                    }
                } catch (IOException | JSONException e) {
                    if (s.isClosed()) return;
                }
            }
        }).start();
    }

    private void stopUdp() {
        if (socket != null) socket.close();
        socket = null;
        if (lock != null && lock.isHeld()) lock.release();
        lock = null;
    }

    /** Leitet empfangene Pakete unverändert an ein zweites Ziel weiter. */
    private static final class Forwarder {
        private DatagramSocket out;
        private InetSocketAddress target;

        synchronized void configure(boolean enabled, String addr, int port) {
            target = null;
            if (!enabled || !addr.matches(IPV4) || port < 1 || port > 65535) return;
            try {
                if (out == null) {
                    out = new DatagramSocket();
                    out.setBroadcast(true);
                }
                target = new InetSocketAddress(InetAddress.getByName(addr), port);
            } catch (IOException ignored) { }
        }

        synchronized void send(byte[] data, int len, InetAddress from, int fromPort) throws IOException {
            if (target == null) return;
            // Schutz vor Schleifen: eigene weitergeleitete Pakete nicht erneut senden.
            if (fromPort == out.getLocalPort() && Core.isOwnAddress(from.getHostAddress())) return;
            out.send(new DatagramPacket(data, len, target));
        }

        synchronized void close() {
            if (out != null) out.close();
            out = null;
            target = null;
        }
    }
}
