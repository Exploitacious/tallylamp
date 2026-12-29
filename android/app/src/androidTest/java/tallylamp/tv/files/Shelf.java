package tallylamp.tv.files;

import android.content.ContentProvider;
import android.content.ContentValues;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import java.io.IOException;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.Locale;

/** The one file of {@link Picks}: subtitles that say every three seconds which line it is. */
public class Shelf extends ContentProvider {
    @Override
    public boolean onCreate() {
        return true;
    }

    @Override
    public Cursor query(Uri uri, String[] columns, String where, String[] args, String order) {
        if (uri.getPath().endsWith("9")) throw new SecurityException("Permission Denial: reading this needs a permission"); // it reaches whoever asked
        MatrixCursor c = new MatrixCursor(new String[] {"_display_name"});
        c.addRow(new Object[] {"The Film.en.srt"});
        return c;
    }

    @Override
    public ParcelFileDescriptor openFile(Uri uri, String mode) throws java.io.FileNotFoundException {
        if (uri.getPath().endsWith("9")) throw new IllegalStateException("this app has fallen over");
        return openPipeHelper(uri, "text/plain", null, null, (to, at, type, options, nothing) -> {
            try (OutputStream out = new ParcelFileDescriptor.AutoCloseOutputStream(to)) {
                for (int i = 0; i < 38; i++) {
                    out.write(String.format(Locale.US, "%d\n00:%02d:%02d,000 --> 00:%02d:%02d,900\nA line from the box %d\n\n", i + 1, i * 3 / 60, i * 3 % 60, (i * 3 + 2) / 60, (i * 3 + 2) % 60, i).getBytes(StandardCharsets.UTF_8));
                }
            } catch (IOException e) {
                android.util.Log.w("Shelf", "nobody read it to the end", e);
            }
        });
    }

    @Override
    public String getType(Uri uri) {
        return "application/octet-stream";
    }

    @Override
    public Uri insert(Uri uri, ContentValues values) {
        return null;
    }

    @Override
    public int delete(Uri uri, String where, String[] args) {
        return 0;
    }

    @Override
    public int update(Uri uri, ContentValues values, String where, String[] args) {
        return 0;
    }
}
