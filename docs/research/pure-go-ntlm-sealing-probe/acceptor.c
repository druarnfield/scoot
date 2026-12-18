/* gss-ntlmssp acceptor speaking a length-prefixed pipe protocol on stdin/stdout.
 * Sealed messages travel in the SSAS frame: u16 dataSize | u16 tokenSize | ciphertext | token. */
#include <gssapi/gssapi.h>
#include <gssapi/gssapi_ext.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
static gss_OID_desc ntlm = {10, (void *)"\x2b\x06\x01\x04\x01\x82\x37\x02\x02\x0a"};
static void die(const char *w, OM_uint32 a, OM_uint32 b) { fprintf(stderr, "ACCEPTOR FAIL %s maj=%x min=%u\n", w, a, b); exit(1); }
static unsigned char *rd(size_t *n) {
	unsigned char h[4]; if (fread(h, 1, 4, stdin) != 4) die("read hdr", 0, 0);
	*n = h[0] | h[1] << 8 | h[2] << 16 | (size_t)h[3] << 24;
	unsigned char *b = malloc(*n ? *n : 1); if (*n && fread(b, 1, *n, stdin) != *n) die("read body", 0, 0); return b;
}
static void wr(const void *b, size_t n) {
	unsigned char h[4] = {n, n >> 8, n >> 16, n >> 24}; fwrite(h, 1, 4, stdout); fwrite(b, 1, n, stdout); fflush(stdout);
}
static void pattern(unsigned char *p, size_t n, int salt) { for (size_t i = 0; i < n; i++) p[i] = (unsigned char)('A' + (i + salt) % 26); }
int main(void) {
	OM_uint32 maj, min, flags = 0; gss_OID_set_desc ms = {1, &ntlm};
	gss_cred_id_t sc; gss_ctx_id_t ctx = GSS_C_NO_CONTEXT;
	if ((maj = gss_acquire_cred(&min, GSS_C_NO_NAME, 0, &ms, GSS_C_ACCEPT, &sc, NULL, NULL))) die("acquire", maj, min);
	for (int leg = 0; leg < 2; leg++) {
		size_t n; unsigned char *t = rd(&n); gss_buffer_desc in = {n, t}, out = GSS_C_EMPTY_BUFFER;
		maj = gss_accept_sec_context(&min, &ctx, sc, &in, GSS_C_NO_CHANNEL_BINDINGS, NULL, NULL, &out, &flags, NULL, NULL);
		if (GSS_ERROR(maj)) die("accept", maj, min);
		wr(out.value, out.length);
	}
	fprintf(stderr, "acceptor: context complete, conf=%d integ=%d\n", !!(flags & GSS_C_CONF_FLAG), !!(flags & GSS_C_INTEG_FLAG));
	for (int i = 0;; i++) {
		size_t n; unsigned char *f = rd(&n); if (n == 0) break;
		size_t ds = f[0] | f[1] << 8, ts = f[2] | f[3] << 8;
		if (4 + ds + ts != n) die("frame length", 0, 0);
		unsigned char *j = malloc(ds + ts); memcpy(j, f + 4 + ds, ts); memcpy(j + ts, f + 4, ds); /* token first, GSS order */
		gss_buffer_desc in = {ds + ts, j}, out = GSS_C_EMPTY_BUFFER; int conf = 0;
		if ((maj = gss_unwrap(&min, ctx, &in, &out, &conf, NULL))) die("unwrap", maj, min);
		unsigned char *want = malloc(ds); pattern(want, ds, i);
		if (out.length != ds || memcmp(out.value, want, ds)) die("plaintext mismatch", 0, 0);
		fprintf(stderr, "acceptor: msg %d plain=%zu token=%zu unwrap OK conf=%d\n", i, ds, ts, conf);
		/* reply: wrap the same-length pattern with salt i+100, then lay out in frame order */
		unsigned char *p = malloc(ds); pattern(p, ds, i + 100);
		gss_buffer_desc pin = {ds, p}, w = GSS_C_EMPTY_BUFFER;
		if ((maj = gss_wrap(&min, ctx, 1, GSS_C_QOP_DEFAULT, &pin, &conf, &w))) die("wrap", maj, min);
		size_t tl = w.length - ds; unsigned char *fr = malloc(4 + w.length);
		fr[0] = ds; fr[1] = ds >> 8; fr[2] = tl; fr[3] = tl >> 8;
		memcpy(fr + 4, (unsigned char *)w.value + tl, ds); memcpy(fr + 4 + ds, w.value, tl);
		wr(fr, 4 + w.length);
	}
	return 0;
}
