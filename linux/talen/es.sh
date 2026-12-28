# shellcheck shell=bash disable=SC2034
# Vertaling voor installeer.sh, met de Engelse tekst als sleutel.
declare -A V=(
    ["Error"]="Error"
    ["[Y/n]"]="[S/n]"
    ["no more input"]="no hay más entrada"
    ["run this script with sudo:"]="ejecuta este script con sudo:"
    ["this script needs systemd"]="este script necesita systemd"
    ["Remove the program, service and settings of $NAAM?"]="¿Eliminar el programa, el servicio y los ajustes de $NAAM?"
    ["Removed. adb was left in place."]="Eliminado. adb sigue instalado."
    ["1. Install the program"]="1. Instalar el programa"
    ["unsupported processor type:"]="tipo de procesador no compatible:"
    ["missing; extract the whole archive:"]="falta; descomprime el archivo completo:"
    ["Done"]="Listo"
    ["2. Check adb"]="2. Comprobar adb"
    ["adb is needed to talk to the phone. Install it now?"]="Se necesita adb para comunicarse con el teléfono. ¿Instalarlo ahora?"
    ["it does not work without adb"]="no funciona sin adb"
    ["unknown package manager; install adb yourself and run this script again"]="gestor de paquetes desconocido; instala adb tú y vuelve a ejecutar este script"
    ["adb was not found after installation"]="no se encuentra adb tras la instalación"
    ["Found"]="Encontrado"
    ["3. Connect the phone"]="3. Conectar el teléfono"
    ["Another phone is still waiting for permission. Continue anyway?"]="Otro teléfono aún espera permiso. ¿Continuar de todos modos?"
    ["Phone found: tap Allow on its screen."]="Teléfono encontrado: toca Permitir en su pantalla."
    ["The phone is not responding: unplug the cable and connect it again."]="El teléfono no responde: desconecta el cable y vuelve a conectarlo."
    ["No phone found yet."]="Aún no se ha encontrado ningún teléfono."
    ["Press Enter to search again (Ctrl+C stops)"]="Pulsa Intro para buscar de nuevo (Ctrl+C para salir)"
    ["4. Choose metrics"]="4. Elegir métricas"
    ["Reading sensors..."]="Leyendo los sensores..."
    ["no metrics found"]="no se han encontrado métricas"
    ["none"]="ninguna"
    ["is not in the list."]="no está en la lista."
    ["is not one you chose."]="no es una de las que has elegido."
    ["Phone"]="Teléfono"
    ["Use this phone as a screen?"]="¿Usar este teléfono como pantalla?"
    ["Name"]="Nombre"
    ["Type the numbers in the order you want to see them, separated by spaces."]="Escribe los números en el orden en que quieres verlos, separados por espacios."
    ["Which of those large"]="Cuáles en grande"
    ["no phone set up"]="ningún teléfono configurado"
    ["5. Start the service"]="5. Iniciar el servicio"
    ["the service does not start; see:"]="el servicio no se inicia; consulta:"
    ["Done with the phone? Turn off USB debugging and revoke its authorisations. If you turned off Auto Blocker, turn it back on."]="¿Has terminado con el teléfono? Desactiva la depuración USB y revoca sus autorizaciones. Si desactivaste Auto Blocker, vuelve a activarlo."
    ["not installed yet; run this script without options first"]="aún no está instalado; ejecuta primero este script sin opciones"
    ["The settings window is available until you press Ctrl+C. The service then starts again."]="La ventana de ajustes está disponible hasta que pulses Ctrl+C. Después el servicio vuelve a iniciarse."
    ["While it is available, other accounts on this server can use it too."]="Mientras esté disponible, otras cuentas de este servidor también pueden usarla."
    ["On your own computer (stop the app there first, it uses the same ports):"]="En tu propio ordenador (cierra antes la aplicación allí, usa los mismos puertos):"
    ["Note: this adb cannot use its own socket. Other accounts on this server can reach the phone through port 5037."]="Atención: este adb no puede usar un socket propio. Otras cuentas de este servidor pueden acceder al teléfono por el puerto 5037."
)
uitleg_telefoon() { cat <<'T'
En el teléfono (Android 5 o posterior):
  a. Ajustes > Acerca del teléfono > Información de software:
     toca 7 veces Número de compilación.
     (Pixel, OnePlus: Información del teléfono > Número de compilación.
     Xiaomi: toca la versión de MIUI o del SO.)
  b. Activa «Depuración USB» en Opciones de desarrollador.
     ¿Aparece en gris en un Samsung? Desactiva Auto Blocker en Seguridad y privacidad.
  c. Conecta el teléfono a este servidor con un cable de datos y desbloquéalo.
  d. Marca «Permitir siempre» y toca Permitir.
T
}
uitleg_klaar() { cat <<T

Listo. El panel se abre en el teléfono y a partir de ahora arranca con el servidor.
Toca la pantalla para verlo a pantalla completa.

Para cambiarlo más adelante:
  - vuelve a ejecutar este script, o
  - abre la ventana de ajustes durante un rato, por ejemplo para cambiar los colores:
      sudo bash $0 --settings

Estado:    systemctl status $NAAM
Mensajes:  journalctl -u $NAAM
Eliminar:  sudo bash $0 --remove
T
}
