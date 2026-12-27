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
        setResult(RESULT_OK, new Intent().setData(Uri.parse("content://tallylamp.tv.files/7")).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION));
        finish();
    }
}
