# Only the parts of ZXing that the scanner uses go into the app. Everything keeps its own name and code.
-dontobfuscate
-dontoptimize
-keep class io.github.rdjv.phonedashboard.** { *; }
