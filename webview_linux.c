//go:build linux && cgo

#include <gtk/gtk.h>
#include <string.h>
#include <webkit2/webkit2.h>

typedef struct {
    const char *title, *uri, *script, *success, *failure;
    int width, height;
    unsigned int timeout;
    gboolean direct;
    GtkWidget *window;
    WebKitWebView *view;
    GUri *origin;
    GAsyncQueue *result;
    guint timer;
    char *value;
} WdttDialog;

static void dialog_destroyed(GtkWidget *window, WdttDialog *dialog) {
    if (dialog->timer != 0)
        g_source_remove(dialog->timer);
    g_signal_handlers_disconnect_by_data(dialog->view, dialog);
    WebKitUserContentManager *manager = webkit_web_view_get_user_content_manager(dialog->view);
    g_signal_handlers_disconnect_by_data(manager, dialog);
    g_uri_unref(dialog->origin);
    g_async_queue_push(dialog->result, dialog->value ? dialog->value : g_strdup("error:cancelled"));
}

static void dialog_finish(WdttDialog *dialog, char *value) {
    dialog->value = value;
    gtk_widget_destroy(dialog->window);
}

static gboolean dialog_timeout(gpointer data) {
    WdttDialog *dialog = data;
    dialog->timer = 0;
    dialog_finish(dialog, g_strdup("error:время ожидания истекло"));
    return G_SOURCE_REMOVE;
}

static gboolean is_vk_domain(const char *host) {
    return g_str_equal(host, "vk.ru") || g_str_equal(host, "vk.com") ||
           g_str_has_suffix(host, ".vk.ru") || g_str_has_suffix(host, ".vk.com");
}

static gboolean dialog_trusted_page(WdttDialog *dialog) {
    const char *address = webkit_web_view_get_uri(dialog->view);
    GUri *uri = address ? g_uri_parse(address, G_URI_FLAGS_NONE, NULL) : NULL;
    if (!uri)
        return FALSE;
    const char *scheme = g_uri_get_scheme(uri);
    const char *host = g_uri_get_host(uri);
    gboolean trusted = host && scheme &&
        ((g_str_equal(scheme, g_uri_get_scheme(dialog->origin)) &&
          g_ascii_strcasecmp(host, g_uri_get_host(dialog->origin)) == 0 &&
          g_uri_get_port(uri) == g_uri_get_port(dialog->origin)) ||
         (g_str_equal(scheme, "https") && is_vk_domain(host) &&
          (g_uri_get_port(uri) == -1 || g_uri_get_port(uri) == 443)));
    g_uri_unref(uri);
    return trusted;
}

static void dialog_message(WebKitJavascriptResult *result, WdttDialog *dialog, gboolean failed) {
    JSCValue *value = webkit_javascript_result_get_js_value(result);
    if (dialog->value || !jsc_value_is_string(value) || !dialog_trusted_page(dialog))
        return;
    char *message = jsc_value_to_string(value);
    g_strstrip(message);
    if (!failed && (!*message || strpbrk(message, "\r\n"))) {
        g_free(message);
        message = g_strdup("error:некорректный ответ");
    } else if (failed) {
        char *error = g_strconcat("error:", message, NULL);
        g_free(message);
        message = error;
    }
    dialog_finish(dialog, message);
}

static void dialog_success(WebKitUserContentManager *manager, WebKitJavascriptResult *result, WdttDialog *dialog) {
    dialog_message(result, dialog, FALSE);
}

static void dialog_failure(WebKitUserContentManager *manager, WebKitJavascriptResult *result, WdttDialog *dialog) {
    dialog_message(result, dialog, TRUE);
}

static gboolean dialog_load_failed(WebKitWebView *view, WebKitLoadEvent event,
                                   const char *uri, GError *error, WdttDialog *dialog) {
    if (g_error_matches(error, WEBKIT_NETWORK_ERROR, WEBKIT_NETWORK_ERROR_CANCELLED) ||
        g_error_matches(error, WEBKIT_POLICY_ERROR, WEBKIT_POLICY_ERROR_FRAME_LOAD_INTERRUPTED_BY_POLICY_CHANGE))
        return FALSE;
    dialog_finish(dialog, g_strdup("error:не удалось загрузить страницу VK"));
    return TRUE;
}

static gboolean dialog_start(gpointer data) {
    WdttDialog *dialog = data;
    dialog->origin = g_uri_parse(dialog->uri, G_URI_FLAGS_NONE, NULL);
    if (!dialog->origin || !g_uri_get_host(dialog->origin) || !gtk_init_check(NULL, NULL)) {
        if (dialog->origin)
            g_uri_unref(dialog->origin);
        g_async_queue_push(dialog->result, g_strdup("error:не удалось открыть окно WebKitGTK"));
        return G_SOURCE_REMOVE;
    }

    dialog->window = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    gtk_window_set_title(GTK_WINDOW(dialog->window), dialog->title);
    gtk_window_set_default_size(GTK_WINDOW(dialog->window), dialog->width, dialog->height);
    g_signal_connect(dialog->window, "destroy", G_CALLBACK(dialog_destroyed), dialog);

    WebKitWebContext *context = webkit_web_context_new_ephemeral();
    if (dialog->direct) {
        webkit_website_data_manager_set_network_proxy_settings(
            webkit_web_context_get_website_data_manager(context), WEBKIT_NETWORK_PROXY_MODE_NO_PROXY, NULL);
    }
    dialog->view = WEBKIT_WEB_VIEW(webkit_web_view_new_with_context(context));
    g_object_unref(context);
    webkit_settings_set_hardware_acceleration_policy(webkit_web_view_get_settings(dialog->view),
        WEBKIT_HARDWARE_ACCELERATION_POLICY_NEVER);
    WebKitUserContentManager *manager = webkit_web_view_get_user_content_manager(dialog->view);
    char *success_signal = g_strconcat("script-message-received::", dialog->success, NULL);
    char *failure_signal = g_strconcat("script-message-received::", dialog->failure, NULL);
    g_signal_connect(manager, success_signal, G_CALLBACK(dialog_success), dialog);
    g_signal_connect(manager, failure_signal, G_CALLBACK(dialog_failure), dialog);
    g_free(success_signal);
    g_free(failure_signal);
    webkit_user_content_manager_register_script_message_handler(manager, dialog->success);
    webkit_user_content_manager_register_script_message_handler(manager, dialog->failure);

    WebKitUserScript *script = webkit_user_script_new(dialog->script, WEBKIT_USER_CONTENT_INJECT_TOP_FRAME,
        WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START, NULL, NULL);
    webkit_user_content_manager_add_script(manager, script);
    webkit_user_script_unref(script);

    gtk_container_add(GTK_CONTAINER(dialog->window), GTK_WIDGET(dialog->view));
    g_signal_connect(dialog->view, "load-failed", G_CALLBACK(dialog_load_failed), dialog);
    dialog->timer = g_timeout_add_seconds(dialog->timeout, dialog_timeout, dialog);
    gtk_widget_show_all(dialog->window);
    webkit_web_view_load_uri(dialog->view, dialog->uri);
    return G_SOURCE_REMOVE;
}

char *wdtt_dialog(const char *title, const char *uri, const char *script,
                  const char *success, const char *failure, int width, int height,
                  unsigned int timeout, gboolean direct) {
    WdttDialog dialog = {
        .title = title, .uri = uri, .script = script, .success = success, .failure = failure,
        .width = width, .height = height, .timeout = timeout, .direct = direct, .result = g_async_queue_new(),
    };
    g_idle_add(dialog_start, &dialog);
    char *value = g_async_queue_pop(dialog.result);
    g_async_queue_unref(dialog.result);
    return value;
}
