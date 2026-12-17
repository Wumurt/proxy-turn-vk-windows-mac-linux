//go:build linux && cgo

#include <gtk/gtk.h>
#include <libayatana-appindicator/app-indicator.h>
#include "_cgo_export.h"

static AppIndicator *indicator;
static GtkWidget *status_item;
static GtkWidget *menu;

static void tray_connection_changed(AppIndicator *item, gboolean connected, gpointer data) {
    wdttTrayConnected(connected);
}

static void tray_show(GtkMenuItem *item, gpointer data) {
    wdttTrayShow();
}

static void tray_quit(GtkMenuItem *item, gpointer data) {
    wdttTrayQuit();
}

static gboolean tray_init(gpointer icon) {
    indicator = app_indicator_new("windtt", icon, APP_INDICATOR_CATEGORY_APPLICATION_STATUS);
    g_signal_connect(indicator, "connection-changed", G_CALLBACK(tray_connection_changed), NULL);
    menu = gtk_menu_new();
    g_object_ref_sink(menu);
    status_item = gtk_menu_item_new_with_label("Туннель: выключен");
    gtk_widget_set_sensitive(status_item, FALSE);
    GtkWidget *show = gtk_menu_item_new_with_label("Показать WinDTT");
    GtkWidget *quit = gtk_menu_item_new_with_label("Выход");
    g_signal_connect(show, "activate", G_CALLBACK(tray_show), NULL);
    g_signal_connect(quit, "activate", G_CALLBACK(tray_quit), NULL);
    gtk_menu_shell_append(GTK_MENU_SHELL(menu), status_item);
    gtk_menu_shell_append(GTK_MENU_SHELL(menu), show);
    gtk_menu_shell_append(GTK_MENU_SHELL(menu), quit);
    gtk_widget_show_all(menu);
    app_indicator_set_menu(indicator, GTK_MENU(menu));
    app_indicator_set_secondary_activate_target(indicator, show);
    app_indicator_set_status(indicator, APP_INDICATOR_STATUS_ACTIVE);
    return G_SOURCE_REMOVE;
}

static gboolean tray_update(gpointer status) {
    if (status_item)
        gtk_menu_item_set_label(GTK_MENU_ITEM(status_item), status);
    return G_SOURCE_REMOVE;
}

static gboolean tray_remove(gpointer data) {
    if (indicator) {
        app_indicator_set_status(indicator, APP_INDICATOR_STATUS_PASSIVE);
        g_clear_object(&indicator);
        gtk_widget_destroy(menu);
        g_clear_object(&menu);
        status_item = NULL;
    }
    return G_SOURCE_REMOVE;
}

void wdtt_tray_init(const char *icon) {
    g_idle_add_full(G_PRIORITY_DEFAULT_IDLE, tray_init, g_strdup(icon), g_free);
}

void wdtt_tray_update(const char *status) {
    g_idle_add_full(G_PRIORITY_DEFAULT_IDLE, tray_update, g_strdup(status), g_free);
}

void wdtt_tray_remove(void) {
    g_idle_add(tray_remove, NULL);
}
