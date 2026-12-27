package tallylamp.other;

import android.app.Activity;
import android.os.Bundle;
import android.util.Log;
import android.widget.TextView;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;

/**
 * Plays nothing, and fetches what it is given as a player would, with nothing but the address. In plain Java: this runs in the test's own package, where the app and its Kotlin are not. What came of it is in the
 * log under its name, where the test can read it.
 */
public class OtherPlayer extends Activity {
    private volatile boolean gone;

    @Override
    protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        String at = getIntent().getDataString();
        TextView says = new TextView(this);
        says.setText("Another app plays " + getIntent().getStringExtra("title"));
        says.setTextSize(28);
        says.setPadding(80, 80, 80, 80);
        says.setFocusable(true);
        setContentView(says);
        Log.i("OtherPlayer", "opened type=" + getIntent().getType() + " title=" + getIntent().getStringExtra("title") + " position=" + getIntent().getIntExtra("position", -1));
        new Thread(() -> {
            for (int n = 0; !gone && n < 60; n++) {
                try {
                    HttpURLConnection c = (HttpURLConnection) new URL(at).openConnection();
                    c.setRequestProperty("Range", "bytes=0-65535");
                    int status = c.getResponseCode();
                    int bytes = 0;
                    if (status < 400) try (InputStream in = c.getInputStream()) {
                        byte[] some = new byte[8192];
                        for (int r; (r = in.read(some)) > 0 && bytes < 65536; ) bytes += r;
                    }
                    Log.i("OtherPlayer", "fetched status=" + status + " bytes=" + bytes);
                    Thread.sleep(1000);
                } catch (Exception e) {
                    Log.i("OtherPlayer", "failed " + e);
                    return;
                }
            }
        }).start();
    }

    @Override
    protected void onDestroy() {
        gone = true;
        super.onDestroy();
    }
}
