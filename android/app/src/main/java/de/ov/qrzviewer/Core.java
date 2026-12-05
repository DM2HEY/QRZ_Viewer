package de.ov.qrzviewer;

import java.io.*;
import java.net.*;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.util.*;
import java.util.regex.*;
import javax.xml.parsers.DocumentBuilderFactory;
import org.w3c.dom.*;

/** Programmlogik ohne Android-Abhängigkeiten: QRZ, BNetzA, UDP-Formate. */
public final class Core {
    public static final String VERSION = "0.91";
    /** GitHub-Repository für die Updateprüfung ("name/projekt"). */
    public static final String DEFAULT_REPO = "DM2HEY/QRZ_Viewer";
    public static final String AGENT = "QRZViewerAndroid" + VERSION;
    static final String BROWSER = "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Mobile Safari/537.36 " + AGENT;

    public static class NotFound extends Exception {
        NotFound(String m) { super(m); }
    }

    // ---------- HTTP ----------
    static byte[] readAll(InputStream in, int limit) throws IOException {
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        byte[] buf = new byte[8192];
        for (int n; (n = in.read(buf)) > 0; ) {
            if (out.size() + n > limit) throw new IOException("Antwort zu groß");
            out.write(buf, 0, n);
        }
        return out.toByteArray();
    }

    static byte[] http(String url, String post, String agent) throws IOException {
        HttpURLConnection c = (HttpURLConnection) new URL(url).openConnection();
        c.setConnectTimeout(15000);
        c.setReadTimeout(25000);
        c.setRequestProperty("User-Agent", agent);
        c.setRequestProperty("Accept-Language", "de-DE,de;q=0.9");
        try {
            if (post != null) {
                c.setDoOutput(true);
                c.setRequestProperty("Content-Type", "application/x-www-form-urlencoded");
                try (OutputStream o = c.getOutputStream()) { o.write(post.getBytes(StandardCharsets.UTF_8)); }
            }
            if (c.getResponseCode() != 200) throw new IOException("Server antwortet mit HTTP " + c.getResponseCode());
            try (InputStream in = c.getInputStream()) { return readAll(in, 12 << 20); }
        } finally {
            c.disconnect();
        }
    }

    static String form(Map<String, String> m) throws IOException {
        StringBuilder b = new StringBuilder();
        for (Map.Entry<String, String> e : m.entrySet()) {
            if (b.length() > 0) b.append('&');
            b.append(URLEncoder.encode(e.getKey(), "UTF-8")).append('=').append(URLEncoder.encode(e.getValue(), "UTF-8"));
        }
        return b.toString();
    }

    static Map<String, String> map(String... kv) {
        Map<String, String> m = new LinkedHashMap<>();
        for (int i = 0; i < kv.length; i += 2) m.put(kv[i], kv[i + 1]);
        return m;
    }

    static String get(Map<String, String> m, String key) { // getOrDefault gibt es erst ab Android 7
        String v = m.get(key);
        return v == null ? "" : v;
    }

    // ---------- QRZ ----------
    public static final class Response {
        public final Map<String, String> session = new HashMap<>(), callsign = new HashMap<>();
    }

    public static Response parse(byte[] xml) throws Exception {
        DocumentBuilderFactory f = DocumentBuilderFactory.newInstance();
        f.setExpandEntityReferences(false);
        Document d = f.newDocumentBuilder().parse(new ByteArrayInputStream(xml));
        Response r = new Response();
        fill(d, "Session", r.session);
        fill(d, "Callsign", r.callsign);
        return r;
    }

    private static void fill(Document d, String tag, Map<String, String> into) {
        NodeList l = d.getElementsByTagName(tag);
        if (l.getLength() == 0) return;
        for (Node n = l.item(0).getFirstChild(); n != null; n = n.getNextSibling())
            if (n.getNodeType() == Node.ELEMENT_NODE) into.put(n.getNodeName(), n.getTextContent().trim());
    }

    static final Pattern SESSION = Pattern.compile("(?s)<Session\\b[^>]*>.*?</Session>");

    /** Trennt die html=-Antwort: [0] = HTML der Bio, [1] = Sitzungsblock oder null. */
    public static String[] splitBio(String body) {
        String s = body.replace("\uFEFF", "").trim();
        if (!(s.startsWith("<?xml") || s.startsWith("<QRZDatabase")) || !s.substring(0, Math.min(600, s.length())).contains("<QRZDatabase"))
            return new String[]{s, null};
        s = s.replaceFirst("(?s)^<\\?xml.*?\\?>", "").trim().replaceFirst("^<QRZDatabase\\b[^>]*>", "");
        String session = null;
        Matcher m = SESSION.matcher(s);
        if (m.find()) {
            session = "<QRZDatabase>" + m.group() + "</QRZDatabase>";
            s = s.substring(0, m.start()) + s.substring(m.end());
        }
        s = s.trim();
        if (s.endsWith("</QRZDatabase>")) s = s.substring(0, s.length() - 14).trim();
        return new String[]{s, session};
    }

    public static final class Qrz {
        private final String url;
        private String user = "", pass = "", key;

        public Qrz(String url) { this.url = url; }

        public synchronized void credentials(String u, String p) {
            if (!u.equals(user) || !p.equals(pass)) { user = u; pass = p; key = null; }
        }

        static Exception error(Map<String, String> s) {
            String e = get(s, "Error"), m = get(s, "Message");
            String text = (e + " " + m).trim();
            if (text.toLowerCase(Locale.ROOT).contains("password incorrect"))
                return new Exception("Anmeldung fehlgeschlagen: Benutzername oder Passwort falsch.");
            return new Exception("QRZ.com meldet: " + (text.isEmpty() ? "keine Sitzung erhalten" : text));
        }

        public synchronized Map<String, String> login() throws Exception {
            key = null;
            if (user.isEmpty() || pass.isEmpty())
                throw new Exception("Keine Zugangsdaten gespeichert. Bitte in den Einstellungen eintragen.");
            Response r = parse(http(url, form(map("username", user, "password", pass, "agent", AGENT)), AGENT));
            key = r.session.remove("Key");
            if (key == null) throw error(r.session);
            return r.session;
        }

        public synchronized Response lookup(String call) throws Exception {
            for (int attempt = 0; ; attempt++) {
                boolean fresh = key == null;
                if (fresh) login();
                Response r = parse(http(url, form(map("s", key, "callsign", call)), AGENT));
                String k = r.session.remove("Key");
                if (k == null) {
                    key = null;
                    if (attempt == 0 && !fresh) continue;
                    throw error(r.session);
                }
                key = k;
                if (!r.callsign.containsKey("call")) {
                    if (get(r.session, "Error").toLowerCase(Locale.ROOT).startsWith("not found")) throw new NotFound(call);
                    throw error(r.session);
                }
                return r;
            }
        }

        public synchronized String bio(String call) throws Exception {
            for (int attempt = 0; ; attempt++) {
                boolean fresh = key == null;
                if (fresh) login();
                byte[] raw = http(url, form(map("s", key, "html", call)), AGENT);
                String[] parts = splitBio(new String(raw, StandardCharsets.UTF_8));
                if (!parts[0].isEmpty() || parts[1] == null) return parts[0];
                Response r = parse(parts[1].getBytes(StandardCharsets.UTF_8));
                if (r.session.containsKey("Key")) return "";
                key = null;
                if (attempt > 0 || fresh) throw error(r.session);
            }
        }
    }

    public static String bioDocument(String bio) {
        if (bio.trim().isEmpty()) return "";
        return "<!doctype html><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">"
            + "<base href=\"https://www.qrz.com/\" target=\"_blank\"><style>html{background:#fff;color:#111}"
            + "body{font:14px sans-serif;margin:10px;overflow-wrap:break-word}img,table{max-width:100%!important;height:auto}</style>"
            + bio.replaceAll("(?is)<meta\\b[^>]*http-equiv[^>]*>|<base\\b[^>]*>", "");
    }

    // ---------- Bundesnetzagentur ----------
    public static final String BNETZA = "https://ans.bundesnetzagentur.de/Amateurfunk/Rufzeichen.aspx";
    static final Pattern INPUT = Pattern.compile("(?is)<input\\b[^>]*>");
    static final Pattern ATTR = Pattern.compile("(?is)\\s(type|name|value)\\s*=\\s*\"([^\"]*)\"");
    static final Pattern TABLE = Pattern.compile("(?is)<table\\b[^>]*\\sid\\s*=\\s*[\"']?DG_RZ\\b.*?</table>");
    static final Pattern CELL = Pattern.compile("(?is)<td\\b[^>]*>(.*?)</td>");

    public static String bnetzaForm(String url, String call) throws Exception {
        return bnetzaPost(bnetzaFields(url), call);
    }

    /** Eine Suche mit den (wiederverwendbaren) versteckten Formularfeldern. */
    public static String bnetzaPost(Map<String, String> base, String call) throws IOException {
        Map<String, String> fields = new LinkedHashMap<>(base);
        fields.put("Text1", call);
        fields.put("Bt_Suche", "Suche starten");
        return form(fields);
    }

    public static Map<String, String> bnetzaFields(String url) throws Exception {
        String page = new String(http(url, null, BROWSER), StandardCharsets.UTF_8);
        Map<String, String> fields = new LinkedHashMap<>();
        Matcher m = INPUT.matcher(page);
        while (m.find()) {
            Map<String, String> a = new HashMap<>();
            Matcher at = ATTR.matcher(m.group());
            while (at.find()) a.put(at.group(1).toLowerCase(Locale.ROOT), at.group(2));
            if ("hidden".equalsIgnoreCase(a.get("type")) && a.containsKey("name")) fields.put(a.get("name"), unescape(get(a, "value")));
        }
        if (!fields.containsKey("__VIEWSTATE")) throw new Exception("die Suchseite der Bundesnetzagentur hat sich geändert");
        return fields;
    }

    static final Pattern ENTITY = Pattern.compile("&(#\\d{1,6}|#[xX][0-9a-fA-F]{1,5}|[a-zA-Z]{2,6});");
    private static final Map<String, String> NAMED = map("amp", "&", "lt", "<", "gt", ">", "quot", "\"", "apos", "'",
        "nbsp", " ", "auml", "ä", "ouml", "ö", "uuml", "ü", "Auml", "Ä", "Ouml", "Ö", "Uuml", "Ü", "szlig", "ß",
        "eacute", "é", "egrave", "è");

    static String unescape(String s) {
        Matcher m = ENTITY.matcher(s);
        StringBuffer out = new StringBuffer();
        while (m.find()) {
            String e = m.group(1), r = NAMED.get(e);
            if (e.startsWith("#")) {
                boolean hex = e.charAt(1) == 'x' || e.charAt(1) == 'X';
                int n = Integer.parseInt(e.substring(hex ? 2 : 1), hex ? 16 : 10);
                if (Character.isValidCodePoint(n)) r = new String(Character.toChars(n));
            }
            m.appendReplacement(out, Matcher.quoteReplacement(r == null ? m.group() : r));
        }
        m.appendTail(out);
        return out.toString();
    }

    /** Macht aus dem HTML einer Zelle reinen Text. */
    static String cellText(String html) {
        String s = html.replaceAll("(?i)<br\\s*/?>", ", ").replaceAll("<[^>]*>", "");
        return unescape(s).replace('\u00a0', ' ').replaceAll("\\s+", " ").replaceAll("^[ ,;]+|[ ,;]+$", "");
    }

    /**
     * Eintrag zum Rufzeichen (class, personal, holder, location) oder null, wenn es
     * keinen gibt. Verglichen wird der Text der ersten Spalte; unklare Antworten sind ein Fehler.
     */
    public static Map<String, String> bnetzaResult(String page, String call) throws Exception {
        Matcher t = TABLE.matcher(page);
        if (t.find()) {
            for (String row : t.group().split("(?i)<tr\\b")) {
                String[] cells = {"", "", "", "", ""};
                Matcher c = CELL.matcher(row);
                for (int i = 0; i < cells.length && c.find(); i++) cells[i] = cellText(c.group(1));
                if (cells[0].equalsIgnoreCase(call))
                    return map("class", cells[1], "personal", cells[2], "holder", cells[3], "location", cells[4]);
            }
        }
        if (page.replaceAll("<[^>]*>", " ").replaceAll("\\s+", " ").contains("Kein Rufzeichen zu Ihrer Abfrage gefunden")) return null;
        throw new Exception("unerwartete Antwort der Bundesnetzagentur");
    }

    public static Map<String, String> bnetzaCheck(String url, String call) throws Exception {
        return bnetzaResult(new String(http(url, bnetzaForm(url, call), BROWSER), StandardCharsets.UTF_8), call);
    }


    // ---------- Wildcard-Suche (Verzeichnis der Bundesnetzagentur) ----------
    // Die Bundesnetzagentur kennt nur "*" als Joker für genau ein Zeichen; "*" (beliebig viele
    // Zeichen) wird deshalb auf mehrere Abfragen verteilt.
    public static final int WILD_MAX_RESULTS = 60, WILD_QRZ_CHECKS = 20;
    static final String WILD_ERR_GENERAL = "Das Muster ist zu allgemein. Bitte mehr feste Zeichen oder weniger Platzhalter verwenden.";
    static final String WILD_ERR_GERMAN = "Die Wildcard-Suche gilt für deutsche Rufzeichen (DA bis DR), z. B. DL*ABC oder DK1?? .";
    static final String WILD_ERR_FEW = "Bitte ein Muster mit mindestens drei festen Zeichen eingeben.";
    static final Pattern WILD_INPUT = Pattern.compile("[A-Z0-9*?]{3,13}");
    static final Pattern GERMAN = Pattern.compile("D[A-R]\\d{1,4}[A-Z]{1,7}");

    public static boolean isWildcard(String s) { return s != null && (s.indexOf('*') >= 0 || s.indexOf('?') >= 0); }

    public static String wildNormalize(String q) throws Exception {
        String p = (q == null ? "" : q.replace("Ø", "0").trim()).toUpperCase(Locale.ROOT);
        if (!WILD_INPUT.matcher(p).matches() || p.charAt(0) != 'D'
            || !(p.charAt(1) == '*' || p.charAt(1) == '?' || (p.charAt(1) >= 'A' && p.charAt(1) <= 'R')))
            throw new Exception(WILD_ERR_GERMAN);
        int fixed = 0;
        for (char ch : p.toCharArray()) if (ch != '*' && ch != '?') fixed++;
        if (fixed < 3) throw new Exception(WILD_ERR_FEW);
        return p;
    }

    public static Pattern wildPattern(String p) {
        StringBuilder b = new StringBuilder();
        for (char ch : p.toCharArray()) b.append(ch == '*' ? ".*" : ch == '?' ? "." : String.valueOf(ch));
        return Pattern.compile(b.toString());
    }

    static final Pattern PREFIX = Pattern.compile("D(?:[A-R](?:\\d{1,4}(?:[A-Z]{1,7})?)?)?");
    static final String ALPHABET = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ";
    static final int WILD_MAX_QUERIES = 100;

    public static class WildQueries {
        public final List<String> queries = new ArrayList<>();
        public boolean incomplete;
    }

    /**
     * Verteilt das Muster auf Abfragen für die Bundesnetzagentur. Deren Suche erlaubt genau einen Joker "*",
     * der kein oder ein Zeichen ersetzt. Jedes "*" wird auf 0 bis 5 Zeichen ausgedehnt; alle Stellen bis auf
     * die letzte unbekannte werden Zeichen für Zeichen durchprobiert.
     */
    public static WildQueries wildQueries(String p) throws Exception {
        int stars = 0;
        for (char ch : p.toCharArray()) if (ch == '*') stars++;
        if (stars > 2) throw new Exception(WILD_ERR_GENERAL);
        int limit = stars == 2 ? 3 : 5;
        List<String[]> variants = new ArrayList<>(); // {Muster mit ?, Zahl der ergänzten Zeichen}
        int[] k = new int[stars];
        while (true) {
            StringBuilder b = new StringBuilder();
            int s = 0, extra = 0;
            for (char ch : p.toCharArray()) {
                if (ch == '*') { for (int i = 0; i < k[s]; i++) b.append('?'); extra += k[s]; s++; }
                else b.append(ch);
            }
            if (b.length() >= 4 && b.length() <= 13) variants.add(new String[]{b.toString(), String.valueOf(extra)});
            int i = stars - 1;
            while (i >= 0 && ++k[i] > limit) { k[i] = 0; i--; }
            if (i < 0) break;
        }
        if (variants.isEmpty()) throw new Exception(WILD_ERR_GERMAN);
        Collections.sort(variants, (x, y) -> Integer.parseInt(x[1]) - Integer.parseInt(y[1])); // stabil
        WildQueries res = new WildQueries();
        Set<String> seen = new HashSet<>();
        for (String[] v : variants) {
            List<String> fresh = new ArrayList<>();
            for (String q : wildExpand(v[0])) if (!seen.contains(q)) fresh.add(q);
            if (res.queries.size() + fresh.size() > WILD_MAX_QUERIES) {
                if (res.queries.isEmpty()) throw new Exception(WILD_ERR_GENERAL);
                res.incomplete = true;
                return res;
            }
            for (String q : fresh) { seen.add(q); res.queries.add(q); }
        }
        return res;
    }

    static List<String> wildExpand(String items) {
        List<Integer> pos = new ArrayList<>();
        for (int i = 0; i < items.length(); i++) if (items.charAt(i) == '?') pos.add(i);
        List<String> out = new ArrayList<>();
        if (pos.isEmpty()) { out.add(items); return out; }
        wildDfs(new StringBuilder(items), pos, 0, out);
        return out;
    }

    private static void wildDfs(StringBuilder cur, List<Integer> pos, int n, List<String> out) {
        if (n == pos.size() - 1) {
            cur.setCharAt(pos.get(n), '*');
            String s = cur.toString();
            for (String r : new String[]{"A", "1", ""})
                if (GERMAN.matcher(s.replace("*", r)).matches()) { out.add(s); break; }
            cur.setCharAt(pos.get(n), '?');
            return;
        }
        for (char ch : ALPHABET.toCharArray()) {
            cur.setCharAt(pos.get(n), ch);
            if (PREFIX.matcher(cur.substring(0, pos.get(n + 1))).matches()) wildDfs(cur, pos, n + 1, out);
        }
        cur.setCharAt(pos.get(n), '?');
    }

    /** Alle Zeilen der Ergebnistabelle (call, class, personal, holder, location). */
    public static List<Map<String, String>> bnetzaRows(String page) throws Exception {
        List<Map<String, String>> rows = new ArrayList<>();
        Matcher t = TABLE.matcher(page);
        if (t.find()) {
            for (String row : t.group().split("(?i)<tr\\b")) {
                String[] cells = {"", "", "", "", ""};
                Matcher c = CELL.matcher(row);
                for (int i = 0; i < cells.length && c.find(); i++) cells[i] = cellText(c.group(1));
                String call = cells[0].toUpperCase(Locale.ROOT);
                if (GERMAN.matcher(call).matches())
                    rows.add(map("call", call, "class", cells[1], "personal", cells[2], "holder", cells[3], "location", cells[4]));
            }
        }
        if (!rows.isEmpty()) return rows;
        if (page.replaceAll("<[^>]*>", " ").replaceAll("\\s+", " ").contains("Kein Rufzeichen zu Ihrer Abfrage gefunden")) return rows;
        throw new Exception("unerwartete Antwort der Bundesnetzagentur");
    }

    public static class WildResult {
        public final List<Map<String, String>> rows = new ArrayList<>();
        public int failed;
        public boolean incomplete;
    }

    public static WildResult bnetzaSearch(String url, String p) throws Exception {
        WildQueries wq = wildQueries(p);
        Pattern re = wildPattern(p);
        final Map<String, String> base = bnetzaFields(url);
        final WildResult res = new WildResult();
        res.incomplete = wq.incomplete;
        final Set<String> seen = new HashSet<>();
        final Exception[] last = {null};
        java.util.concurrent.ExecutorService ex = java.util.concurrent.Executors.newFixedThreadPool(8);
        try {
            List<java.util.concurrent.Future<?>> fs = new ArrayList<>();
            for (final String q : wq.queries) {
                fs.add(ex.submit(() -> {
                    try {
                        String page = new String(http(url, bnetzaPost(base, q), BROWSER), StandardCharsets.UTF_8);
                        List<Map<String, String>> got = bnetzaRows(page);
                        synchronized (res) {
                            for (Map<String, String> r : got)
                                if (re.matcher(r.get("call")).matches() && seen.add(r.get("call"))) res.rows.add(r);
                        }
                    } catch (Exception e) {
                        synchronized (res) { res.failed++; last[0] = e; }
                    }
                    return null;
                }));
            }
            for (java.util.concurrent.Future<?> f : fs) f.get();
        } finally {
            ex.shutdown();
        }
        if (res.failed == wq.queries.size()) throw last[0];
        Collections.sort(res.rows, (a, b) -> a.get("call").compareTo(b.get("call")));
        return res;
    }

    // ---------- UDP ----------
    public static String cleanCall(String s) {
        s = s.trim().toUpperCase(Locale.ROOT);
        return s.matches("[A-Z0-9/-]{3,20}") && s.matches(".*[0-9].*") && s.matches(".*[A-Z].*") ? s : null;
    }

    static final Pattern ADIF = Pattern.compile("(?i)<call:(\\d{1,3})(?::[a-z])?>");

    static String adifCall(String s) {
        String call = null;
        Matcher m = ADIF.matcher(s);
        while (m.find()) {
            int end = m.end() + Integer.parseInt(m.group(1));
            if (end <= s.length()) {
                String c = cleanCall(s.substring(m.end(), end));
                if (c != null) call = c;
            }
        }
        return call;
    }

    /** Angaben eines per UDP gemeldeten QSOs. */
    public static final class Qso {
        public String call, source = "", mode = "", submode = "", grid = "";
        public long freqHz;
        Qso(String call) { this.call = call; }
    }

    static final String LOCATOR = "[A-R]{2}[0-9]{2}([A-X]{2}([0-9]{2})?)?";

    static String cleanMode(String s) {
        s = s.trim().toUpperCase(Locale.ROOT);
        return s.matches("[A-Z0-9 +/_-]{1,16}") ? s : "";
    }

    static String cleanGrid(String s) {
        s = s.trim().toUpperCase(Locale.ROOT);
        if (s.length() > 8) s = s.substring(0, 8);
        return s.matches(LOCATOR) ? s : "";
    }

    static final Pattern ADIF_FIELD = Pattern.compile("(?i)<(freq|mode|submode|gridsquare):(\\d{1,3})(?::[a-z])?>");

    /**
     * Letzter ADIF-Datensatz mit Rufzeichen, oder null. Der Text ist als ISO-8859-1
     * gelesen, damit die ADIF-Längen (Bytes) stimmen; alle Werte hier sind ASCII.
     */
    static Qso adifInfo(String s) {
        String call = null;
        int at = 0;
        Matcher m = ADIF.matcher(s);
        while (m.find()) {
            int end = m.end() + Integer.parseInt(m.group(1));
            at = m.start();
            if (end <= s.length()) {
                String c = cleanCall(s.substring(m.end(), end));
                if (c != null) call = c;
            }
        }
        if (call == null) return null;
        String low = s.toLowerCase(Locale.ROOT);
        int start = 0, end = s.length(), i;
        for (String tag : new String[]{"<eor>", "<eoh>"}) {
            i = low.lastIndexOf(tag, at - tag.length());
            if (i >= 0 && i + tag.length() > start) start = i + tag.length();
        }
        i = low.indexOf("<eor>", at);
        if (i >= 0) end = i;
        String rec = s.substring(start, end);
        Qso q = new Qso(call);
        Matcher f = ADIF_FIELD.matcher(rec);
        while (f.find()) {
            int stop = f.end() + Integer.parseInt(f.group(2));
            if (stop > rec.length()) continue;
            String v = rec.substring(f.end(), stop);
            switch (f.group(1).toLowerCase(Locale.ROOT)) {
                case "freq": q.freqHz = mhzToHz(v); break;
                case "mode": q.mode = cleanMode(v); break;
                case "submode": q.submode = cleanMode(v); break;
                default: q.grid = cleanGrid(v);
            }
        }
        return q;
    }

    static long mhzToHz(String s) {
        s = s.trim();
        if (!s.matches("\\d{0,6}(\\.\\d{0,12})?") || s.isEmpty() || s.equals(".")) return 0;
        double f = Double.parseDouble(s);
        return f > 0 && f < 1e6 ? Math.round(f * 1e6) : 0;
    }

    private static String qtString(ByteBuffer b, java.nio.charset.Charset cs) {
        int n = b.getInt();
        if (n == -1) return "";
        if (n < 0 || n > b.remaining()) throw new IllegalArgumentException("Länge");
        byte[] x = new byte[n];
        b.get(x);
        return new String(x, cs);
    }

    private static String qtString(ByteBuffer b) { return qtString(b, StandardCharsets.UTF_8); }

    private static Qso wsjtx(ByteBuffer b) {
        b.position(8);
        int type = b.getInt();
        qtString(b); // Kennung des Programms
        if (type == 12) return adifInfo(qtString(b, StandardCharsets.ISO_8859_1));
        if (type != 5) return null;
        b.position(b.position() + 12); // QDateTime
        int spec = b.get();
        if (spec == 2) b.getInt(); else if (spec != 0 && spec != 1) return null;
        String call = cleanCall(qtString(b));
        if (call == null) return null;
        Qso q = new Qso(call);
        try { // danach: Locator, Sendefrequenz (Hz), Betriebsart
            String grid = qtString(b);
            long f = b.getLong();
            q.grid = cleanGrid(grid);
            if (f > 0 && f < 1000000000000L) q.freqHz = f;
            q.mode = cleanMode(qtString(b));
        } catch (RuntimeException ignored) { } // kürzeres Paket
        return q;
    }

    static final Pattern N1MM = Pattern.compile("(?is)<contact(info|replace)[\\s>]");
    static final Pattern XML_CALL = Pattern.compile("(?i)<call>([^<]*)</call>");
    static final Pattern XML_FIELD = Pattern.compile("(?i)<(txfreq|rxfreq|mode|gridsquare)>([^<]*)</");

    private static Qso n1mm(String s) {
        Matcher m = XML_CALL.matcher(s);
        String call = m.find() ? cleanCall(unescape(m.group(1))) : null;
        if (call == null) return null;
        Qso q = new Qso(call);
        long rx = 0;
        Matcher f = XML_FIELD.matcher(s);
        while (f.find()) {
            String name = f.group(1).toLowerCase(Locale.ROOT), v = unescape(f.group(2)).trim();
            // N1MM gibt Frequenzen in Schritten von 10 Hz an.
            long hz = v.matches("\\d{1,11}") ? Long.parseLong(v) * 10 : 0;
            if (name.equals("txfreq")) q.freqHz = hz;
            else if (name.equals("rxfreq")) rx = hz;
            else if (name.equals("mode")) q.mode = cleanMode(v);
            else q.grid = cleanGrid(v);
        }
        if (q.freqHz == 0) q.freqHz = rx;
        return q;
    }

    /** Erkennt das Format und liefert die Angaben zum QSO oder null. */
    public static Qso datagram(byte[] data, int len) {
        try {
            ByteBuffer b = ByteBuffer.wrap(data, 0, len);
            Qso q;
            String source;
            if (len >= 4 && b.getInt(0) == 0xadbccbda) {
                q = wsjtx(b);
                source = "WSJT-X";
            } else {
                String s = new String(data, 0, len, StandardCharsets.ISO_8859_1);
                if (N1MM.matcher(s).find()) {
                    q = n1mm(new String(data, 0, len, StandardCharsets.UTF_8));
                    source = "N1MM-XML";
                } else {
                    q = adifInfo(s);
                    source = "ADIF";
                }
            }
            if (q != null) q.source = source;
            return q;
        } catch (RuntimeException e) { // beschädigtes Paket
            return null;
        }
    }

    // ---------- Entfernung ----------
    /** Mitte eines Locator-Feldes als {Breite, Länge} oder null. */
    public static double[] gridPos(String loc) {
        loc = loc == null ? "" : loc.toUpperCase(Locale.ROOT);
        if (loc.length() > 8) loc = loc.substring(0, 8);
        if (!loc.matches(LOCATOR)) return null;
        double lon = (loc.charAt(0) - 'A') * 20 - 180 + (loc.charAt(2) - '0') * 2;
        double lat = (loc.charAt(1) - 'A') * 10 - 90 + (loc.charAt(3) - '0');
        double w = 2, h = 1;
        if (loc.length() >= 6) {
            w = 2.0 / 24;
            h = 1.0 / 24;
            lon += (loc.charAt(4) - 'A') * w;
            lat += (loc.charAt(5) - 'A') * h;
            if (loc.length() == 8) {
                w /= 10;
                h /= 10;
                lon += (loc.charAt(6) - '0') * w;
                lat += (loc.charAt(7) - '0') * h;
            }
        }
        return new double[]{lat + h / 2, lon + w / 2};
    }

    static int distanceKm(double[] a, double[] b) {
        double r = Math.PI / 180;
        double h = Math.pow(Math.sin((b[0] - a[0]) * r / 2), 2)
            + Math.cos(a[0] * r) * Math.cos(b[0] * r) * Math.pow(Math.sin((b[1] - a[1]) * r / 2), 2);
        return (int) Math.round(2 * 6371 * Math.asin(Math.min(1, Math.sqrt(h))));
    }

    /** Liefert die QRZ-Daten zur Station oder null. */
    public interface Station { Map<String, String> data(); }

    /** Genauer Locator aus dem Paket, sonst Position aus QRZ.com, sonst grober Locator. */
    public static Integer stationDistance(String own, String packetGrid, Station qrz) {
        double[] me = gridPos(own);
        if (me == null) return null;
        double[] packet = gridPos(packetGrid);
        if (packet != null && packetGrid.length() >= 6) return distanceKm(me, packet);
        Map<String, String> d = qrz.data();
        if (d != null && !get(d, "geoloc").matches("dxcc|state|none")) { // sonst nur Gebietsmitte
            try {
                double[] p = {Double.parseDouble(get(d, "lat")), Double.parseDouble(get(d, "lon"))};
                if (p[0] != 0 || p[1] != 0) return distanceKm(me, p);
            } catch (NumberFormatException ignored) { }
            double[] g = gridPos(get(d, "grid"));
            if (g != null) return distanceKm(me, g);
        }
        return packet == null ? null : distanceKm(me, packet);
    }

    // ---------- MQTT-Nachricht ----------
    public static String operatingMode(String mode) {
        mode = mode.toUpperCase(Locale.ROOT);
        if (mode.isEmpty()) return "";
        if (mode.matches("CW|CW-R|CWR")) return "CW";
        if (mode.matches("SSB|USB|LSB|FM|AM|PHONE|DV|DIGITALVOICE|DSTAR|C4FM|DMR|FREEDV")) return "Phone";
        return "Digital";
    }

    /** Nur Zeichen, die in Rufzeichen und Betriebsarten vorkommen: kein Maskieren nötig. */
    private static String jsonText(String s) {
        return s.isEmpty() ? "null" : "\"" + s.replaceAll("[^A-Za-z0-9 +/_-]", "") + "\"";
    }

    public static String message(Qso q, Integer distance) {
        String mode = q.submode.isEmpty() ? q.mode : q.submode;
        String operating = operatingMode(q.mode.isEmpty() ? mode : q.mode);
        return "{\"rufzeichen\":" + jsonText(q.call)
            + ",\"frequenz_mhz\":" + (q.freqHz > 0 ? java.math.BigDecimal.valueOf(q.freqHz, 6).stripTrailingZeros().toPlainString() : "null")
            + ",\"betriebsart\":" + jsonText(operating)
            + ",\"entfernung_km\":" + (distance == null ? "null" : distance.toString())
            + ",\"mode\":" + jsonText(mode) + "}";
    }

    // ---------- MQTT 3.1.1 (nur Senden, QoS 0) ----------
    public static final class Mqtt {
        public String host = "", user = "", pass = "", topic = "qrzviewer/qso";
        public int port = 1883;
        public boolean tls;
    }

    private static byte[] mqttString(String s) throws IOException {
        byte[] b = s.getBytes(StandardCharsets.UTF_8);
        ByteArrayOutputStream o = new ByteArrayOutputStream();
        o.write(b.length >> 8);
        o.write(b.length & 255);
        o.write(b);
        return o.toByteArray();
    }

    private static byte[] join(byte[]... parts) {
        ByteArrayOutputStream o = new ByteArrayOutputStream();
        for (byte[] p : parts) o.write(p, 0, p.length);
        return o.toByteArray();
    }

    private static byte[] mqttPacket(int kind, byte[] body) {
        ByteArrayOutputStream o = new ByteArrayOutputStream();
        o.write(kind);
        int n = body.length;
        do {
            int d = n % 128;
            n /= 128;
            o.write(n > 0 ? d | 128 : d);
        } while (n > 0);
        return join(o.toByteArray(), body);
    }

    public static void mqttPublish(Mqtt c, String topic, String payload) throws Exception {
        if (c.host.isEmpty()) throw new Exception("kein MQTT-Server eingetragen");
        String addr = c.host + ":" + c.port;
        Socket s = new Socket();
        try {
            try {
                s.connect(new InetSocketAddress(c.host, c.port), 6000);
                s.setSoTimeout(8000);
                if (c.tls) {
                    javax.net.ssl.SSLSocket t = (javax.net.ssl.SSLSocket) ((javax.net.ssl.SSLSocketFactory)
                        javax.net.ssl.SSLSocketFactory.getDefault()).createSocket(s, c.host, c.port, true);
                    s = t;
                    t.startHandshake();
                    // Ein SSLSocket prüft den Servernamen nicht selbst.
                    if (!javax.net.ssl.HttpsURLConnection.getDefaultHostnameVerifier().verify(c.host, t.getSession()))
                        throw new IOException("Zertifikat passt nicht zum Servernamen");
                }
            } catch (IOException e) {
                throw new Exception("MQTT-Server " + addr + " nicht erreichbar (" + e.getMessage() + ")");
            }
            byte[] id = new byte[5];
            new java.security.SecureRandom().nextBytes(id);
            StringBuilder name = new StringBuilder("qrzv-");
            for (byte x : id) name.append(String.format("%02x", x));
            int flags = 0x02; // saubere Sitzung
            byte[] login = mqttString(name.toString());
            if (!c.user.isEmpty()) {
                flags |= 0x80;
                login = join(login, mqttString(c.user));
                if (!c.pass.isEmpty()) {
                    flags |= 0x40;
                    login = join(login, mqttString(c.pass));
                }
            }
            OutputStream o = s.getOutputStream();
            o.write(mqttPacket(0x10, join(mqttString("MQTT"), new byte[]{4, (byte) flags, 0, 30}, login)));
            o.flush();
            byte[] ack = new byte[4];
            try {
                new DataInputStream(s.getInputStream()).readFully(ack);
            } catch (IOException e) {
                ack[0] = 0;
            }
            if (ack[0] != 0x20 || ack[1] != 2)
                throw new Exception("MQTT: keine gültige Antwort vom Server (Port oder TLS-Einstellung prüfen)");
            if (ack[3] == 4) throw new Exception("MQTT: Benutzername oder Passwort falsch");
            if (ack[3] == 5) throw new Exception("MQTT: nicht berechtigt");
            if (ack[3] != 0) throw new Exception("MQTT: Verbindung abgelehnt (Code " + ack[3] + ")");
            o.write(mqttPacket(0x30, join(mqttString(topic), payload.getBytes(StandardCharsets.UTF_8))));
            o.write(new byte[]{(byte) 0xE0, 0});
            o.flush();
        } finally {
            s.close();
        }
    }

    // ---------- Netzwerk ----------
    /** IPv4-Adressen aller aktiven Netzwerkadapter als {Adresse, Name}. */
    public static List<String[]> ownIps() {
        List<String[]> out = new ArrayList<>();
        try {
            for (NetworkInterface i : Collections.list(NetworkInterface.getNetworkInterfaces())) {
                if (!i.isUp() || i.isLoopback()) continue;
                for (InetAddress a : Collections.list(i.getInetAddresses()))
                    if (a instanceof Inet4Address && !a.isLinkLocalAddress()) out.add(new String[]{a.getHostAddress(), i.getName()});
            }
        } catch (SocketException | NullPointerException ignored) { }
        return out;
    }

    public static boolean isOwnAddress(String ip) {
        if (ip.startsWith("127.")) return true;
        for (String[] a : ownIps()) if (a[0].equals(ip)) return true;
        return false;
    }

    /** Würde die Weiterleitung die eigenen Pakete wieder empfangen? */
    public static boolean forwardLoops(String listenAddr, int listenPort, String target, int port) {
        return port == listenPort && (target.equals("0.0.0.0") || target.equals(listenAddr)
            || target.endsWith(".255") || isOwnAddress(target));
    }

    // ---------- Updateprüfung über GitHub ----------
    static final String REPO = "[A-Za-z0-9-]{1,39}/[A-Za-z0-9._-]{1,100}";

    public static String cleanRepo(String s) {
        return s.trim().replaceFirst("^(https://)?(github\\.com/)?", "").replaceAll("^/+|/+$", "").replaceFirst("\\.git$", "");
    }

    public static boolean validRepo(String s) { return s.matches(REPO); }

    static List<Integer> versionParts(String v) {
        List<Integer> out = new ArrayList<>();
        for (String p : v.trim().replaceFirst("^[vV]+", "").split("\\.")) {
            Matcher m = Pattern.compile("^\\d{1,9}").matcher(p);
            if (!m.find()) break;
            out.add(Integer.parseInt(m.group()));
            if (m.end() < p.length()) break;
        }
        return out;
    }

    /** Vergleicht Zahl für Zahl: 0.10 ist neuer als 0.9. */
    public static boolean newerVersion(String latest, String current) {
        List<Integer> a = versionParts(latest), b = versionParts(current);
        for (int i = 0; i < a.size() || i < b.size(); i++) {
            int x = i < a.size() ? a.get(i) : 0, y = i < b.size() ? b.get(i) : 0;
            if (x != y) return x > y;
        }
        return false;
    }

    public static final class Update {
        public String latest, url;
        public boolean newer;
    }

    public static Update checkUpdate(String api, String repo) throws Exception {
        if (!validRepo(repo)) throw new Exception("Kein GitHub-Repository eingetragen (Form: name/projekt).");
        String body;
        try {
            HttpURLConnection c = (HttpURLConnection) new URL(api + "/repos/" + repo + "/releases/latest").openConnection();
            c.setConnectTimeout(12000);
            c.setReadTimeout(12000);
            c.setRequestProperty("User-Agent", AGENT);
            c.setRequestProperty("Accept", "application/vnd.github+json");
            try {
                int code = c.getResponseCode();
                if (code == 404) throw new Exception("Keine Veröffentlichung gefunden (Repository privat, falsch geschrieben oder ohne Release).");
                if (code == 403 || code == 429) throw new Exception("GitHub begrenzt gerade die Anfragen. Bitte später erneut versuchen.");
                if (code != 200) throw new Exception("GitHub antwortet mit HTTP " + code + ".");
                try (InputStream in = c.getInputStream()) { body = new String(readAll(in, 1 << 20), StandardCharsets.UTF_8); }
            } finally {
                c.disconnect();
            }
        } catch (IOException e) {
            throw new Exception("GitHub ist nicht erreichbar.");
        }
        Matcher tag = Pattern.compile("\"tag_name\"\\s*:\\s*\"([^\"\\\\]{1,60})\"").matcher(body);
        if (!tag.find() || versionParts(tag.group(1)).isEmpty()) throw new Exception("Die Antwort von GitHub enthält keine Versionsnummer.");
        Update u = new Update();
        u.latest = tag.group(1);
        u.newer = newerVersion(u.latest, VERSION);
        u.url = "https://github.com/" + repo + "/releases/latest";
        Matcher link = Pattern.compile("\"html_url\"\\s*:\\s*\"([^\"\\\\]{1,300})\"").matcher(body);
        String prefix = "https://github.com/" + repo.toLowerCase(Locale.ROOT) + "/releases/";
        while (link.find())
            if (link.group(1).toLowerCase(Locale.ROOT).startsWith(prefix.toLowerCase(Locale.ROOT))) {
                u.url = link.group(1);
                break;
            }
        return u;
    }
}
