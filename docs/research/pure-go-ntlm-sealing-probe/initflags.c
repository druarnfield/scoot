#include <gssapi/gssapi.h>
#include <stdio.h>
#include <string.h>
static gss_OID_desc ntlm = {10, (void *)"\x2b\x06\x01\x04\x01\x82\x37\x02\x02\x0a"};
int main(void) {
	OM_uint32 maj, min; gss_OID_set_desc ms = {1, &ntlm};
	gss_buffer_desc nb = {strlen("TESTDOM\\probeuser"), "TESTDOM\\probeuser"}, tb = {strlen("MSOLAPSvc.3@ssas.example.com"), "MSOLAPSvc.3@ssas.example.com"};
	gss_name_t cn, tn; gss_cred_id_t cc; gss_ctx_id_t ctx = GSS_C_NO_CONTEXT; gss_buffer_desc in = GSS_C_EMPTY_BUFFER, out = GSS_C_EMPTY_BUFFER;
	gss_import_name(&min, &nb, GSS_C_NT_USER_NAME, &cn); gss_import_name(&min, &tb, GSS_C_NT_HOSTBASED_SERVICE, &tn);
	if ((maj = gss_acquire_cred(&min, cn, 0, &ms, GSS_C_INITIATE, &cc, NULL, NULL))) { printf("acquire %x\n", maj); return 1; }
	maj = gss_init_sec_context(&min, cc, &ctx, tn, &ntlm, GSS_C_MUTUAL_FLAG|GSS_C_REPLAY_FLAG|GSS_C_SEQUENCE_FLAG|GSS_C_CONF_FLAG|GSS_C_INTEG_FLAG, 0, GSS_C_NO_CHANNEL_BINDINGS, &in, NULL, &out, NULL, NULL);
	unsigned char *p = out.value;
	printf("fork NEGOTIATE flags=0x%08x (maj=%x len=%zu)\n", p[12] | p[13] << 8 | p[14] << 16 | (unsigned)p[15] << 24, maj, out.length);
	return 0;
}
