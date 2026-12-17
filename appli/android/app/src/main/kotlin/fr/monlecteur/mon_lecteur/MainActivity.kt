package fr.monlecteur.mon_lecteur

import android.app.UiModeManager
import android.content.Intent
import android.content.res.Configuration
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.core.content.FileProvider
import java.io.File
import java.net.HttpURLConnection
import java.net.URL
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

/**
 * L'appli Flutter (bibliothèque, fiches, profils). Sur Android, la lecture passe par
 * LecteurActivity (Media3, décodage matériel de la box) : le canal « kino/lecteur » la lance
 * et renvoie où on s'est arrêté.
 */
class MainActivity : FlutterActivity() {
    companion object {
        /** Pour que le lecteur signale sa position pendant la lecture (reprise). */
        var canal: MethodChannel? = null
        private const val LECTURE = 4242
    }

    private var enAttente: MethodChannel.Result? = null
    private var jetonEnAttente = 0L

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        val c = MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "kino/lecteur")
        canal = c
        c.setMethodCallHandler { appel, resultat ->
            when (appel.method) {
                "estTele" -> {
                    val ui = getSystemService(UI_MODE_SERVICE) as UiModeManager
                    resultat.success(ui.currentModeType == Configuration.UI_MODE_TYPE_TELEVISION)
                }
                "lire" -> {
                    enAttente?.success(null)
                    enAttente = resultat
                    // Un film encore en petite fenêtre : on l'arrête (sa réponse sera ignorée, voir le jeton)
                    LecteurActivity.actuelle?.arreterDeLoin()
                    jetonEnAttente = System.nanoTime()
                    val i = Intent(this, LecteurActivity::class.java)
                    i.putExtra("jeton", jetonEnAttente)
                    i.putExtra("url", appel.argument<String>("url"))
                    i.putExtra("debut", (appel.argument<Number>("debut") ?: 0).toLong())
                    i.putExtra("introDebut", (appel.argument<Number>("introDebut") ?: -1).toLong())
                    i.putExtra("introFin", (appel.argument<Number>("introFin") ?: -1).toLong())
                    i.putExtra("generiqueFin", (appel.argument<Number>("generiqueFin") ?: -1).toLong())
                    i.putExtra("titre", appel.argument<String>("titre") ?: "")
                    i.putExtra("sousTitre", appel.argument<String>("sousTitre") ?: "")
                    appel.argument<String>("image")?.let { i.putExtra("image", it) }
                    appel.argument<String>("converti")?.let { i.putExtra("converti", it) }
                    appel.argument<String>("sousTitres")?.let { i.putExtra("sousTitres", it) }
                    i.putExtra("duree", (appel.argument<Number>("duree") ?: 0).toLong())
                    i.putExtra("precedent", appel.argument<Boolean>("precedent") ?: false)
                    i.putExtra("suivant", appel.argument<Boolean>("suivant") ?: false)
                    @Suppress("DEPRECATION")
                    startActivityForResult(i, LECTURE)
                }
                "sonsRefuses" -> resultat.success(Sons.refuses(this).toList())
                // liseuse : luminosité de l'écran pour Kino seulement (0 à 1 ; -1 = celle de l'appareil)
                "luminosite" -> {
                    val v = (appel.argument<Number>("valeur") ?: -1).toFloat()
                    window.attributes = window.attributes.apply {
                        screenBrightness = if (v < 0) android.view.WindowManager.LayoutParams.BRIGHTNESS_OVERRIDE_NONE else v.coerceIn(0.01f, 1f)
                    }
                    resultat.success(null)
                }
                // le nom de la télé (Paramètres d'Android → À propos → Nom de l'appareil)
                "nomAppareil" -> resultat.success(
                    Settings.Global.getString(contentResolver, "device_name")?.takeIf { it.isNotBlank() }
                        ?: Settings.Secure.getString(contentResolver, "bluetooth_name")?.takeIf { it.isNotBlank() }
                        ?: Build.MODEL
                )
                // un film est envoyé depuis l'ordinateur pendant qu'un autre passe : on arrête celui-ci (position gardée)
                "arreter" -> {
                    LecteurActivity.actuelle?.arreterDeLoin()
                    resultat.success(null)
                }
                "installerMaj" -> installerMaj(appel.argument<String>("url") ?: "", resultat)
                else -> resultat.notImplemented()
            }
        }
    }

    /**
     * Mise à jour : télécharge l'APK depuis le serveur Kino puis ouvre l'installeur d'Android
     * (qui demande « Installer ? »). La première fois, Android exige d'autoriser Kino à installer
     * des applis : on ouvre cet écran et on répond « autorisation ».
     */
    private fun installerMaj(url: String, resultat: MethodChannel.Result) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && !packageManager.canRequestPackageInstalls()) {
            startActivity(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:$packageName")))
            resultat.success("autorisation")
            return
        }
        Thread {
            try {
                val dossier = File(cacheDir, "maj").apply { mkdirs() }
                val apk = File(dossier, "kino.apk")
                val cx = URL(url).openConnection() as HttpURLConnection
                cx.connectTimeout = 15_000
                cx.readTimeout = 60_000
                if (cx.responseCode != 200) throw Exception("le serveur répond ${cx.responseCode}")
                cx.inputStream.use { entree -> apk.outputStream().use { entree.copyTo(it) } }
                val uri = FileProvider.getUriForFile(this, "$packageName.fichiers", apk)
                val i = Intent(Intent.ACTION_VIEW)
                    .setDataAndType(uri, "application/vnd.android.package-archive")
                    .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
                runOnUiThread {
                    startActivity(i)
                    resultat.success("ok")
                }
            } catch (e: Exception) {
                runOnUiThread { resultat.error("maj", e.message ?: "erreur", null) }
            }
        }.start()
    }

    @Deprecated("startActivityForResult suffit ici")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        @Suppress("DEPRECATION")
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode != LECTURE) return
        if ((data?.getLongExtra("jeton", 0) ?: 0L) != jetonEnAttente) return // ancien lecteur remplacé
        val r = enAttente ?: return
        enAttente = null
        r.success(
            mapOf(
                "position" to (data?.getLongExtra("position", 0) ?: 0L),
                "duree" to (data?.getLongExtra("duree", 0) ?: 0L),
                "fini" to (data?.getBooleanExtra("fini", false) ?: false),
                "suivantTout" to (data?.getBooleanExtra("suivantTout", false) ?: false),
                "erreur" to data?.getStringExtra("erreur"),
                "aller" to data?.getStringExtra("aller"), // ⏮ / ⏭ de la barre : « precedent » ou « suivant »
            )
        )
    }
}
