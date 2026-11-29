package de.ov.qrzviewer;

import android.content.Context;
import android.os.Build;
import android.security.KeyPairGeneratorSpec;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;
import java.math.BigInteger;
import java.nio.charset.StandardCharsets;
import java.security.*;
import java.util.Calendar;
import javax.crypto.*;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;
import javax.security.auth.x500.X500Principal;

/**
 * Verschlüsselt Passwörter mit dem Android-Schlüsselspeicher.
 * Ab Android 6 liegt ein AES-Schlüssel darin. Android 5 kann dort nur RSA:
 * Dann schützt der RSA-Schlüssel einen AES-Schlüssel je Eintrag ("r:...").
 */
final class Vault {
    private Vault() { }

    static String encrypt(Context context, String text) throws Exception {
        if (Build.VERSION.SDK_INT >= 23) return seal(Modern.key(), text);
        byte[] raw = new byte[16];
        new SecureRandom().nextBytes(raw);
        Cipher wrap = Cipher.getInstance("RSA/ECB/PKCS1Padding");
        wrap.init(Cipher.ENCRYPT_MODE, rsa(context).getCertificate().getPublicKey());
        byte[] iv = new byte[12];
        new SecureRandom().nextBytes(iv);
        Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
        c.init(Cipher.ENCRYPT_MODE, new SecretKeySpec(raw, "AES"), new GCMParameterSpec(128, iv));
        return "r:" + b64(wrap.doFinal(raw)) + ":" + b64(iv) + ":" + b64(c.doFinal(text.getBytes(StandardCharsets.UTF_8)));
    }

    static String decrypt(Context context, String stored) throws Exception {
        String[] p = stored.split(":");
        SecretKey key;
        int i = 0;
        if (p[0].equals("r")) { // auch nach einem Android-Update noch lesbar
            Cipher unwrap = Cipher.getInstance("RSA/ECB/PKCS1Padding");
            unwrap.init(Cipher.DECRYPT_MODE, rsa(context).getPrivateKey());
            key = new SecretKeySpec(unwrap.doFinal(un64(p[1])), "AES");
            i = 2;
        } else {
            key = Modern.key();
        }
        Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
        c.init(Cipher.DECRYPT_MODE, key, new GCMParameterSpec(128, un64(p[i])));
        return new String(c.doFinal(un64(p[i + 1])), StandardCharsets.UTF_8);
    }

    private static String seal(SecretKey key, String text) throws Exception {
        Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
        c.init(Cipher.ENCRYPT_MODE, key); // der Schlüsselspeicher wählt den IV
        return b64(c.getIV()) + ":" + b64(c.doFinal(text.getBytes(StandardCharsets.UTF_8)));
    }

    private static String b64(byte[] b) { return Base64.encodeToString(b, Base64.NO_WRAP); }
    private static byte[] un64(String s) { return Base64.decode(s, Base64.NO_WRAP); }

    @SuppressWarnings("deprecation")
    private static synchronized KeyStore.PrivateKeyEntry rsa(Context context) throws Exception {
        KeyStore ks = KeyStore.getInstance("AndroidKeyStore");
        ks.load(null);
        if (!ks.containsAlias("qrz-rsa")) {
            Calendar end = Calendar.getInstance();
            end.add(Calendar.YEAR, 30);
            KeyPairGenerator g = KeyPairGenerator.getInstance("RSA", "AndroidKeyStore");
            g.initialize(new KeyPairGeneratorSpec.Builder(context.getApplicationContext())
                .setAlias("qrz-rsa").setSubject(new X500Principal("CN=QRZ Viewer")).setSerialNumber(BigInteger.ONE)
                .setStartDate(Calendar.getInstance().getTime()).setEndDate(end.getTime()).build());
            g.generateKeyPair();
        }
        return (KeyStore.PrivateKeyEntry) ks.getEntry("qrz-rsa", null);
    }

    /** Eigene Klasse, damit Android 5 die neueren Klassen nie laden muss. */
    private static final class Modern {
        static synchronized SecretKey key() throws Exception {
            KeyStore ks = KeyStore.getInstance("AndroidKeyStore");
            ks.load(null);
            SecretKey k = (SecretKey) ks.getKey("qrz", null);
            if (k != null) return k;
            KeyGenerator g = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore");
            g.init(new KeyGenParameterSpec.Builder("qrz", KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build());
            return g.generateKey();
        }
    }
}
