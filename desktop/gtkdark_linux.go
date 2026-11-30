package main

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>

static gboolean setPreferDark(gpointer data) {
	GtkSettings *s = gtk_settings_get_default();
	if (s) g_object_set(s, "gtk-application-prefer-dark-theme", TRUE, NULL);
	return FALSE;
}

// g_idle_add is thread-safe: the change runs on the GTK main loop.
static void preferDark(void) { g_idle_add(setPreferDark, NULL); }
*/
import "C"

// forceDarkChrome asks GTK for the dark variant of the user's theme, so the native menu bar and title bar
// match the always-dark UI (macOS and Windows get the same through their Wails options).
func forceDarkChrome() { C.preferDark() }
