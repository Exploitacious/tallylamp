package tallylamp.tv.files;

import android.app.Activity;
import android.content.Intent;
import android.net.Uri;
import android.os.Bundle;

/** Stands in for an app of the box that chooses files, and has only one. In Java, because it runs by itself and Kotlin's own library is in the app that is tested. */
public class Picks extends Activity {
    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        setResult(RESULT_OK, new Intent().setData(Uri.parse("content://tallylamp.tv.files/" + which())).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION));
        finish();
    }

    /** A test may want the file of an app that fails: 9 ({@link Shelf}). */
    private static String which() {
        try (java.io.BufferedReader said = new java.io.BufferedReader(new java.io.InputStreamReader(Runtime.getRuntime().exec("getprop debug.tallylamp.pick").getInputStream()))) {
            String it = said.readLine();
            return it == null || it.isEmpty() ? "7" : it;
        } catch (java.io.IOException e) {
            return "7";
        }
    }
}
