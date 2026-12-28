package io.github.rdjv.phonedashboard;

import android.content.res.AssetManager;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.text.SimpleDateFormat;
import java.util.Arrays;
import java.util.Date;
import java.util.Locale;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/**
 * Het voorbeeld: dezelfde pagina als van de computer, met verzonnen cijfers. Zo is te zien wat de app
 * doet zonder computer in de buurt. De pagina en de vertalingen komen bij het bouwen uit web/.
 */
final class Demo {
    private final AssetManager assets;
    private final String lang;
    private final JSONObject texts; // Engelse tekst -> vertaling; leeg bij Engels en Nederlands

    Demo(AssetManager assets) {
        this.assets = assets;
        String l = Locale.getDefault().getLanguage();
        if (l.equals("no") || l.equals("nn")) l = "nb";
        JSONObject t = new JSONObject();
        if (Arrays.asList("de", "fr", "es", "it", "nb", "sv").contains(l)) {
            try {
                t = new JSONObject(read("lang/" + l + ".json"));
            } catch (IOException | JSONException e) {
                l = "en";
            }
        } else if (!l.equals("nl")) {
            l = "en";
        }
        lang = l;
        texts = t;
    }

    Http.Response answer(String path) throws IOException {
        Http.Response r = new Http.Response();
        r.status = 200;
        r.reason = "OK";
        if (path.startsWith("/d/")) {
            String all = texts.length() == 0 ? "{}" : "{\"" + lang + "\":" + texts + "}";
            r.headers.put("content-type", "text/html");
            r.body = read("display.html").replace("/*TEXTS*/{}", all).replace("LOGO_URI", "data:,").getBytes("UTF-8");
        } else if (path.startsWith("/stats/")) {
            r.headers.put("content-type", "application/json");
            try {
                r.body = stats(System.currentTimeMillis() / 1000.0).toString().getBytes("UTF-8");
            } catch (JSONException e) {
                throw new IOException(e);
            }
        } else {
            r.status = 404;
        }
        return r;
    }

    private JSONObject stats(double s) throws JSONException {
        JSONArray t = new JSONArray();
        t.put(tile(tr("%s temperatuur", "%s temperature").replace("%s", "GPU"), "°C", 63 + wave(s, 47, 4), 100).put("warn", 80).put("hot", 88).put("big", true));
        t.put(tile(tr("CPU belasting", "CPU load"), "%", 38 + wave(s, 31, 17) + wave(s, 7, 6), 100).put("big", true));
        t.put(tile(tr("%s belasting", "%s load").replace("%s", "GPU"), "%", 72 + wave(s, 23, 14), 100));
        t.put(tile("RAM", "GB", 19 + wave(s, 90, 1.5), 32));
        t.put(tile(tr("%s vermogen", "%s power").replace("%s", "GPU"), "W", 214 + wave(s, 23, 30), 320));
        t.put(tile("Download", "MB/s", 6 + wave(s, 13, 5), 0));
        t.put(text(tr("Klok", "Clock"), new SimpleDateFormat("HH:mm", Locale.ROOT).format(new Date())));
        t.put(tile(tr("Tokens vandaag", "Tokens today"), "tokens", 4_830_000, 0));

        JSONArray live = new JSONArray();
        live.put(row("Webshop", tr("Denkt na", "Thinking"), "1,2M", "work"));
        live.put(row("Tests", tr("Zoekt in de code", "Searching the code"), "240k", "work").put("c", true));
        live.put(row("Photo album", tr("Schrijft een antwoord", "Writing a reply"), "860k", "work"));
        live.put(row("Website", tr("Wacht op jou", "Waiting for you"), "310k", "wait"));
        t.put(list(tr("Wie werkt waaraan", "Who is working on what"), "3" + tr(" bezig", " working"), live));

        JSONArray use = new JSONArray();
        use.put(bar("Webshop", "2,6M", 1));
        use.put(bar("Photo album", "1,4M", .54));
        use.put(bar("Website", "830k", .32));
        t.put(list(tr("Tokens per project", "Tokens by project"), tr("vandaag", "today"), use));

        JSONArray limits = new JSONArray();
        limits.put(bar(tr("5-uurslimiet", "5-hour limit"), "42%", .42));
        limits.put(bar(tr("Weeklimiet", "Weekly limit"), "27%", .27));
        t.put(list(tr("Limieten", "Limits"), "", limits));

        for (int i = 0; i < t.length(); i++) t.getJSONObject(i).put("id", "demo" + i);
        return new JSONObject().put("tiles", t).put("rotate", 0).put("lang", lang);
    }

    private static double wave(double s, double period, double size) { return size * Math.sin(2 * Math.PI * s / period); }

    private static JSONObject tile(String label, String unit, double value, double max) throws JSONException {
        JSONObject o = new JSONObject().put("label", label).put("unit", unit).put("value", value);
        return max > 0 ? o.put("max", max) : o;
    }

    private static JSONObject text(String label, String text) throws JSONException {
        return new JSONObject().put("label", label).put("unit", "").put("text", text);
    }

    private static JSONObject list(String label, String text, JSONArray rows) throws JSONException {
        return text(label, text).put("kind", "list").put("rows", rows);
    }

    private JSONObject row(String name, String sub, String value, String state) throws JSONException {
        return new JSONObject().put("n", name).put("s", sub).put("v", dec(value)).put("st", state);
    }

    private JSONObject bar(String name, String value, double share) throws JSONException {
        return new JSONObject().put("n", name).put("v", dec(value)).put("p", share);
    }

    private String dec(String v) { return lang.equals("en") ? v.replace(',', '.') : v; }

    private String tr(String nl, String en) { return lang.equals("nl") ? nl : texts.optString(en, en); }

    private String read(String name) throws IOException {
        try (InputStream in = assets.open(name)) {
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            byte[] b = new byte[8192];
            for (int n; (n = in.read(b)) > 0; ) out.write(b, 0, n);
            return out.toString("UTF-8");
        }
    }
}
