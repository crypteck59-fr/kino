package fr.monlecteur.mon_lecteur

import android.app.UiModeManager
import android.content.Intent
import android.content.res.Configuration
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
                    val i = Intent(this, LecteurActivity::class.java)
                    i.putExtra("url", appel.argument<String>("url"))
                    i.putExtra("debut", (appel.argument<Number>("debut") ?: 0).toLong())
                    i.putExtra("titre", appel.argument<String>("titre") ?: "")
                    i.putExtra("sousTitre", appel.argument<String>("sousTitre") ?: "")
                    @Suppress("DEPRECATION")
                    startActivityForResult(i, LECTURE)
                }
                else -> resultat.notImplemented()
            }
        }
    }

    @Deprecated("startActivityForResult suffit ici")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        @Suppress("DEPRECATION")
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode != LECTURE) return
        val r = enAttente ?: return
        enAttente = null
        r.success(
            mapOf(
                "position" to (data?.getLongExtra("position", 0) ?: 0L),
                "duree" to (data?.getLongExtra("duree", 0) ?: 0L),
                "fini" to (data?.getBooleanExtra("fini", false) ?: false),
                "erreur" to data?.getStringExtra("erreur"),
            )
        )
    }
}
