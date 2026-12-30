/* Calls the C ABI through its generated header, as an Apple or C consumer would: create a client, read its
 * status, read its node key, close it, and see the errors the conventions promise. Built and run by
 * scripts/check-cabi.sh on Linux; the Apple jobs link the same header into each slice. */
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "libprairiedirect.h"

static int failures;

#define CHECK(cond, ...)                                                       \
	do {                                                                   \
		if (!(cond)) {                                                 \
			failures++;                                            \
			fprintf(stderr, "FAIL line %d: ", __LINE__);           \
			fprintf(stderr, __VA_ARGS__);                          \
			fprintf(stderr, "\n");                                 \
		}                                                              \
	} while (0)

/* error_code copies the "code" member of the error JSON err into code, which holds n bytes, and returns code. It is empty
 * when err has no code member. */
static const char *error_code(const char *err, char *code, size_t n) {
	const char *p = strstr(err, "\"code\":\"");
	size_t i = 0;
	code[0] = '\0';
	if (p == NULL) {
		return code;
	}
	p += strlen("\"code\":\"");
	while (*p != '\0' && *p != '"' && i + 1 < n) {
		code[i++] = *p++;
	}
	code[i] = '\0';
	return code;
}

/* expect_error checks that err is error JSON whose code is want, and frees it. */
static void expect_error(const char *what, char *err, const char *want) {
	char code[64];
	CHECK(err != NULL, "%s: no error, want %s", what, want);
	if (err != NULL) {
		CHECK(err[0] == '{' && strcmp(error_code(err, code, sizeof code), want) == 0, "%s: error %s, want code %s", what, err, want);
		prairiedirect_free(err);
	}
}

int main(void) {
	uintptr_t h = 0;
	unsigned char key[32], got[32];
	char *err, *text;

	/* New, with no key: the library makes one. */
	err = prairiedirect_new("https://media.example.test", "device-1", NULL, 0, &h);
	CHECK(err == NULL, "new: %s", err ? err : "");
	CHECK(h != 0, "new: the handle is 0");
	if (err != NULL) {
		prairiedirect_free(err);
		return 1;
	}

	/* Status is JSON with a generation and an action list. */
	text = prairiedirect_status(h);
	CHECK(text != NULL, "status: NULL for an open handle");
	if (text != NULL) {
		CHECK(strstr(text, "\"generation\"") != NULL, "status: no generation in %s", text);
		CHECK(strstr(text, "\"actions\"") != NULL, "status: no actions in %s", text);
		prairiedirect_free(text);
	}

	/* The node key is 32 bytes, and a key passed to New comes back unchanged. */
	CHECK(prairiedirect_node_key(h, got) == 32, "node_key: not 32 bytes for a made key");
	memset(key, 7, sizeof key);
	uintptr_t h2 = 0;
	err = prairiedirect_new("https://media.example.test", "device-2", key, 32, &h2);
	CHECK(err == NULL, "new with a key: %s", err ? err : "");
	if (err == NULL) {
		CHECK(prairiedirect_node_key(h2, got) == 32 && memcmp(key, got, 32) == 0, "node_key: not the key passed to new");
		err = prairiedirect_close(h2);
		CHECK(err == NULL, "close h2: %s", err ? err : "");
		if (err != NULL) {
			prairiedirect_free(err);
		}
	} else {
		prairiedirect_free(err);
	}

	/* A bad base URL and a missing out-parameter are invalid_argument. */
	uintptr_t bad = 0;
	expect_error("new with a bad URL", prairiedirect_new("ftp://media.example.test", "device-1", NULL, 0, &bad), "invalid_argument");
	CHECK(bad == 0, "new with a bad URL: wrote a handle");
	expect_error("new without out", prairiedirect_new("https://media.example.test", "device-1", NULL, 0, NULL), "invalid_argument");
	expect_error("set_capability on an unknown handle", prairiedirect_set_capability(h + 1000, "{}"), "invalid_argument");

	/* With no host an automatic device answers at once: regular, with a reason. A cancel that comes first ends the call. */
	text = NULL;
	err = prairiedirect_media_transport(h, 1, &text);
	CHECK(err == NULL, "media_transport: %s", err ? err : "");
	if (err != NULL) {
		prairiedirect_free(err);
	}
	CHECK(text != NULL && strstr(text, "\"media_transport\":\"regular\"") != NULL, "media_transport: %s", text ? text : "NULL");
	if (text != NULL) {
		prairiedirect_free(text);
	}
	prairiedirect_cancel(h, 3);
	expect_error("media_transport after its cancel", prairiedirect_media_transport(h, 3, &text), "cancelled");
	expect_error("media_transport without out", prairiedirect_media_transport(h, 4, NULL), "invalid_argument");
	expect_error("media_transport with call ID 0", prairiedirect_media_transport(h, 0, &text), "invalid_argument");

	/* The plan calls: a plan with no plan_id is invalid, a handle that names no staged plan is not ready, an action that
	 * is not pending is stale, and the calls with no result leave the client open. */
	char auth[] = "{\"bearer\":\"BEARERTOKEN\"}";
	expect_error("stage_plan with a plan that is not a plan", prairiedirect_stage_plan(h, 6, "{}", auth, &text), "invalid_argument");
	expect_error("stage_plan without out", prairiedirect_stage_plan(h, 7, "{}", auth, NULL), "invalid_argument");
	expect_error("stage_plan with an empty bearer", prairiedirect_stage_plan(h, 8, "{}", "{\"bearer\":\"\"}", &text), "invalid_argument");
	expect_error("stage_plan with no authorization", prairiedirect_stage_plan(h, 9, "{}", NULL, &text), "invalid_argument");
	expect_error("open_probe with a bearer that holds a space", prairiedirect_open_probe(h, 10, 1000, "{\"bearer\":\"a b\"}", &text), "invalid_argument");
	expect_error("open_probe without out", prairiedirect_open_probe(h, 11, 1000, auth, NULL), "invalid_argument");
	expect_error("update_authorization with a handle that is not live", prairiedirect_update_authorization(h, "1:plan", auth), "stale");
	expect_error("update_authorization with an empty bearer", prairiedirect_update_authorization(h, "1:plan", "{\"bearer\":\"\"}"), "invalid_argument");
	expect_error("activate_plan with no staged plan", prairiedirect_activate_plan(h, "1:plan"), "not_ready");
	expect_error("dismiss_action with no action", prairiedirect_dismiss_action(h, "a1", ""), "stale");
	prairiedirect_discard_plan(h, "1:plan");
	prairiedirect_close_plan(h, "1:plan");

	/* The background claim has no result to check; the call must link and leave the client open. */
	prairiedirect_set_background_media(h, true);
	prairiedirect_set_background_media(h, false);
	CHECK(prairiedirect_node_key(h, got) == 32, "node_key: the client closed after set_background_media");

	/* A sample that no action asked for is stale. */
	expect_error("sample_failed with no sample", prairiedirect_sample_failed(h, "s1"), "stale");

	/* Close ends the handle once; a second close says closed, and status of a closed handle is NULL. */
	err = prairiedirect_close(h);
	CHECK(err == NULL, "close: %s", err ? err : "");
	if (err != NULL) {
		prairiedirect_free(err);
	}
	expect_error("second close", prairiedirect_close(h), "closed");
	expect_error("set_capability on a closed handle", prairiedirect_set_capability(h, "{}"), "closed");
	expect_error("media_transport on a closed handle", prairiedirect_media_transport(h, 5, &text), "closed");
	CHECK(prairiedirect_status(h) == NULL, "status: not NULL after close");

	if (failures != 0) {
		fprintf(stderr, "%d check(s) failed\n", failures);
		return 1;
	}
	puts("ok: the C ABI created, read and closed a client");
	return 0;
}
