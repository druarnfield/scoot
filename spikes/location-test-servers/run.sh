#!/usr/bin/env bash
# Research spike for #386: start throwaway SFTP, FTPS and S3-compatible
# containers, run the Go trials against them, and remove every container.
#
#   ./run.sh WORKDIR [sftp|ftp|pureftpd|s3 ...]
#
# WORKDIR is a scratch directory this script fills with made-up keys,
# certificates and seed files; it is the only thing mounted into a
# container. Every container is named scoot-research-386-* and publishes
# on 127.0.0.1 only. Images are pinned by the digests that were run.
set -euo pipefail

W=${1:?usage: run.sh WORKDIR [sftp|ftp|s3 ...]}
shift
CASES=${*:-sftp ftp pureftpd s3}
HERE=$(cd "$(dirname "$0")" && pwd)
P=scoot-research-386

SFTP_IMAGE=atmoz/sftp@sha256:cf3fbb95fb4577657af5962164a3dc020df68d56ad416014f5b9fafdec62dbb3 # alpine, 2026-12-23
FTP_IMAGE=delfer/alpine-ftp-server@sha256:b27013e7436cea343826ba7edb77aa3a8b2d22df14e366b82d10a3b0b5ecc880 # vsftpd 3.0.5, 2026-11-14
PUREFTPD_IMAGE=stilliard/pure-ftpd@sha256:7de4f91505b614581c704d0870c971eaabced9084685676849d9466dff17c77d
VGW_IMAGE=versity/versitygw@sha256:6c597c8e9f7aa4ea25ebc1c414349949d1b385a08eac84705e1ec2a876bb8158 # v1.12.0
SWFS_IMAGE=chrislusf/seaweedfs@sha256:99e4fa17c0e5e449e75faa67957a6216b4c342f9c5ab868474c25d5f028c3aef # 4.59
RUSTFS_IMAGE=rustfs/rustfs@sha256:2b7ab5b97481d4670de29826b09999ec809ad94e1825cec39642023477742620 # 1.1.0
S3MOCK_IMAGE=adobe/s3mock@sha256:ab01a6946750f451ca215a47e91030695b260e4003b8a5a6201d25029b8fca92

cleanup() {
  docker ps -a --format '{{.Names}}' | grep "^$P-" | xargs -r docker rm -f -v >/dev/null
}
trap cleanup EXIT

mkdir -p "$W"
W=$(cd "$W" && pwd)
(cd "$HERE" && go build -o "$W/spike" .)

now() { date +%s%N; }

# --- made-up keys, a CA and a server certificate --------------------------
if [ ! -f "$W/done-setup" ]; then
  mkdir -p "$W/sftp/hostkeys" "$W/sftp/keys" "$W/sftp/data" "$W/client" "$W/tls"
  ssh-keygen -q -t ed25519 -N '' -f "$W/sftp/hostkeys/ssh_host_ed25519_key"
  ssh-keygen -q -t rsa -b 2048 -N '' -f "$W/sftp/hostkeys/ssh_host_rsa_key"
  ssh-keygen -q -t ed25519 -N '' -C testuser -f "$W/client/id_ed25519"
  ssh-keygen -q -t rsa -b 2048 -m PEM -N '' -C testuser -f "$W/client/id_rsa_pem"
  ssh-keygen -q -t ed25519 -N 'test-passphrase' -C testuser -f "$W/client/id_enc"
  ssh-keygen -q -t ed25519 -N '' -f "$W/client/wrong_host"
  cp "$W/client/id_ed25519.pub" "$W/client/id_rsa_pem.pub" "$W/client/id_enc.pub" "$W/sftp/keys/"
  printf 'id,name\n1,alpha\n2,beta\n' > "$W/sftp/data/small.csv"
  head -c $((8 << 20)) /dev/urandom > "$W/sftp/data/big.bin"
  chmod 755 "$W/sftp/data" && chmod 644 "$W/sftp/data/"*

  openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj '/CN=test CA' \
    -keyout "$W/tls/ca.key" -out "$W/tls/ca.crt" 2>/dev/null
  openssl req -newkey rsa:2048 -nodes -subj '/CN=ftp.test' \
    -keyout "$W/tls/server.key" -out "$W/tls/server.csr" 2>/dev/null
  printf 'subjectAltName=DNS:ftp.test,IP:127.0.0.1\n' > "$W/tls/ext"
  openssl x509 -req -in "$W/tls/server.csr" -CA "$W/tls/ca.crt" -CAkey "$W/tls/ca.key" \
    -CAcreateserial -days 2 -extfile "$W/tls/ext" -out "$W/tls/server.crt" 2>/dev/null
  chmod 644 "$W/tls/server.key" # read by the container's own users
  touch "$W/done-setup"
fi

# --- SFTP: atmoz/sftp (OpenSSH), key-only user, own host keys -------------
run_sftp() {
  echo "### SFTP: atmoz/sftp"
  export SPIKE_STARTED=$(now)
  docker run -d --name $P-sftp -p 127.0.0.1:23822:22 \
    -v "$W/sftp/hostkeys/ssh_host_ed25519_key:/etc/ssh/ssh_host_ed25519_key:ro" \
    -v "$W/sftp/hostkeys/ssh_host_rsa_key:/etc/ssh/ssh_host_rsa_key:ro" \
    -v "$W/sftp/keys:/home/testuser/.ssh/keys:ro" \
    -v "$W/sftp/data:/home/testuser/data:ro" \
    "$SFTP_IMAGE" testuser::1001 >/dev/null
  # The author's way to get the host key line: ssh-keyscan, once the server answers.
  for _ in $(seq 100); do
    ED=$(ssh-keyscan -p 23822 -t ed25519 127.0.0.1 2>/dev/null || true)
    [ -n "$ED" ] && break; sleep 0.1
  done
  RSA=$(ssh-keyscan -p 23822 -t rsa 127.0.0.1 2>/dev/null)
  echo "$ED" > "$W/client/known_hosts"   # keyscan prints [127.0.0.1]:23822 for a port not 22
  export SPIKE_SFTP_KEY_ED25519="$(cat "$W/client/id_ed25519")"
  export SPIKE_SFTP_KEY_RSA_PEM="$(cat "$W/client/id_rsa_pem")"
  export SPIKE_SFTP_KEY_ENC="$(cat "$W/client/id_enc")"
  export SPIKE_SFTP_KEY_PASS=test-passphrase
  export SPIKE_SFTP_HOSTKEY_ED="$ED" SPIKE_SFTP_HOSTKEY_RSA="$RSA"
  export SPIKE_SFTP_HOSTKEY_WRONG="$(cat "$W/client/wrong_host.pub")"
  echo "keyscan line: $ED"
  "$W/spike" sftp -addr 127.0.0.1:23822 -known-hosts "$W/client/known_hosts" -container $P-sftp || true
  echo "--- OpenSSH per-source penalties, image defaults:"
  "$W/spike" sftp -addr 127.0.0.1:23822 -penalty-only || true
  docker exec $P-sftp sshd -T | grep -i '^persourcepenalties ' || true
  docker logs $P-sftp 2>&1 | grep -i -m2 'penalty' || true
  docker rm -f -v $P-sftp >/dev/null

  echo "--- OpenSSH per-source penalties, switched off by a drop-in:"
  mkdir -p "$W/sftp/sshd.d" && printf 'PerSourcePenalties no\n' > "$W/sftp/sshd.d/no-penalties.conf"
  export SPIKE_STARTED=$(now)
  docker run -d --name $P-sftp-nopenalty -p 127.0.0.1:23825:22 \
    -v "$W/sftp/hostkeys/ssh_host_ed25519_key:/etc/ssh/ssh_host_ed25519_key:ro" \
    -v "$W/sftp/hostkeys/ssh_host_rsa_key:/etc/ssh/ssh_host_rsa_key:ro" \
    -v "$W/sftp/keys:/home/testuser/.ssh/keys:ro" \
    -v "$W/sftp/sshd.d:/etc/ssh/sshd_config.d:ro" \
    "$SFTP_IMAGE" testuser::1001 >/dev/null
  "$W/spike" sftp -addr 127.0.0.1:23825 -penalty-only || true
  docker rm -f -v $P-sftp-nopenalty >/dev/null
}

# --- FTP: delfer/alpine-ftp-server (vsftpd), three listeners --------------
run_ftp() {
  echo "### FTP: delfer/alpine-ftp-server (vsftpd)"
  local tls=(-v "$W/tls:/tls:ro" -e TLS_CERT=/tls/server.crt -e TLS_KEY=/tls/server.key)
  export SPIKE_FTP_PASS=test-password
  export SPIKE_STARTED=$(now)
  docker run -d --name $P-ftps-explicit -p 127.0.0.1:23821:21 -p 127.0.0.1:23830-23834:23830-23834 \
    -e USERS="testuser|$SPIKE_FTP_PASS" -e ADDRESS=127.0.0.1 -e MIN_PORT=23830 -e MAX_PORT=23834 \
    "${tls[@]}" "$FTP_IMAGE" >/dev/null
  docker run -d --name $P-ftps-implicit -p 127.0.0.1:23890:990 -p 127.0.0.1:23835-23839:23835-23839 \
    -e USERS="testuser|$SPIKE_FTP_PASS" -e ADDRESS=127.0.0.1 -e MIN_PORT=23835 -e MAX_PORT=23839 \
    -e CONF_implicit_ssl=YES -e CONF_listen_port=990 "${tls[@]}" "$FTP_IMAGE" >/dev/null
  docker run -d --name $P-ftp-plain -p 127.0.0.1:23824:21 -p 127.0.0.1:23845-23849:23845-23849 \
    -e USERS="testuser|$SPIKE_FTP_PASS" -e ADDRESS=127.0.0.1 -e MIN_PORT=23845 -e MAX_PORT=23849 \
    "$FTP_IMAGE" >/dev/null
  # The implicit server shares the explicit one's files only by upload; seed it too.
  "$W/spike" ftp -explicit 127.0.0.1:23821 -implicit 127.0.0.1:23890 -plain 127.0.0.1:23824 \
    -ca "$W/tls/ca.crt" -container $P-ftps-explicit || true
  echo "--- vsftpd log lines about TLS (explicit server):"
  docker logs $P-ftps-explicit 2>&1 | grep -i -E 'ssl|reuse|tls' | sort | uniq -c | head -10 || true
  docker rm -f -v $P-ftps-explicit $P-ftps-implicit $P-ftp-plain >/dev/null
}

# --- FTP: stilliard/pure-ftpd, which has MLSD --------------------------------
run_pureftpd() {
  export SPIKE_FTP_PASS=test-password
  echo "### FTP: stilliard/pure-ftpd (MLSD, optional explicit TLS)"
  # Mounted where the image looks for it, the certificate (owned by the
  # host's user) made pure-ftpd exit 252 at start; a copy owned by root works.
  mkdir -p "$W/pureftpd" && cat "$W/tls/server.key" "$W/tls/server.crt" > "$W/pureftpd/pure-ftpd.pem"
  chmod 600 "$W/pureftpd/pure-ftpd.pem"
  export SPIKE_STARTED=$(now)
  docker run -d --name $P-pureftpd -p 127.0.0.1:23826:21 -p 127.0.0.1:23850-23859:23850-23859 \
    -e PUBLICHOST=127.0.0.1 -e FTP_PASSIVE_PORTS=23850:23859 -e FTP_MAX_CLIENTS=5 \
    -e FTP_USER_NAME=testuser -e FTP_USER_PASS="$SPIKE_FTP_PASS" -e FTP_USER_HOME=/home/testuser \
    -e ADDED_FLAGS=--tls=1 -v "$W/pureftpd:/mnt/tls:ro" --entrypoint sh "$PUREFTPD_IMAGE" -c \
    'mkdir -p /etc/ssl/private && cp /mnt/tls/pure-ftpd.pem /etc/ssl/private/ && chmod 600 /etc/ssl/private/pure-ftpd.pem && exec /run.sh -l puredb:/etc/pure-ftpd/pureftpd.pdb -E -j -R -P 127.0.0.1' >/dev/null
  "$W/spike" ftp -mlsd 127.0.0.1:23826 -ca "$W/tls/ca.crt" || true
  docker rm -f -v $P-pureftpd >/dev/null
}

# --- S3-compatible stores --------------------------------------------------
run_s3() {
  export SPIKE_S3_ACCESS=testaccesskey SPIKE_S3_SECRET=testsecretkey123
  echo "### S3: versitygw (posix backend), http"
  export SPIKE_STARTED=$(now)
  docker run -d --name $P-vgw -p 127.0.0.1:23870:7070 \
    -e ROOT_ACCESS_KEY_ID=$SPIKE_S3_ACCESS -e ROOT_SECRET_ACCESS_KEY=$SPIKE_S3_SECRET \
    -e VGW_REGION=us-east-1 -e VGW_BACKEND=posix -e VGW_BACKEND_ARG=/tmp/vgw "$VGW_IMAGE" >/dev/null
  "$W/spike" s3 -label versitygw -endpoint http://127.0.0.1:23870 -container $P-vgw || true
  echo "--- seeding by dropping a file into the backend directory:"
  docker exec $P-vgw sh -c 'printf "id\n9\n" > /tmp/vgw/test-bucket/in/dropped.csv'
  "$W/spike" s3 -label versitygw-again -endpoint http://127.0.0.1:23870 2>&1 | grep -E 'ListObjectsV2' || true
  echo "--- the stored bytes changed under the stored checksum (same length, in place):"
  docker exec $P-vgw sh -c 'printf ALPHA | dd of=/tmp/vgw/test-bucket/in/small.csv bs=1 seek=10 conv=notrunc 2>/dev/null'
  "$W/spike" s3 -label versitygw-corrupt -endpoint http://127.0.0.1:23870 -only-get in/small.csv || true
  "$W/spike" s3 -label versitygw-corrupt -endpoint http://127.0.0.1:23870 -only-get in/nochecksum.csv || true
  docker exec $P-vgw sh -c 'printf ALPHA | dd of=/tmp/vgw/test-bucket/in/nochecksum.csv bs=1 seek=10 conv=notrunc 2>/dev/null'
  "$W/spike" s3 -label versitygw-corrupt -endpoint http://127.0.0.1:23870 -only-get in/nochecksum.csv || true
  docker rm -f -v $P-vgw >/dev/null

  echo "### S3: versitygw, https with the test CA"
  export SPIKE_STARTED=$(now)
  docker run -d --name $P-vgw-tls -p 127.0.0.1:23871:7070 -v "$W/tls:/tls:ro" \
    -e ROOT_ACCESS_KEY_ID=$SPIKE_S3_ACCESS -e ROOT_SECRET_ACCESS_KEY=$SPIKE_S3_SECRET \
    -e VGW_REGION=us-east-1 -e VGW_BACKEND=posix -e VGW_BACKEND_ARG=/tmp/vgw \
    -e VGW_ARGS="--cert /tls/server.crt --key /tls/server.key" "$VGW_IMAGE" >/dev/null
  "$W/spike" s3 -label versitygw-https -endpoint https://127.0.0.1:23871 -ca "$W/tls/ca.crt" || true
  docker rm -f -v $P-vgw-tls >/dev/null

  echo "### S3: SeaweedFS (weed mini)"
  export SPIKE_STARTED=$(now)
  docker run -d --name $P-seaweedfs -p 127.0.0.1:23872:8333 --mount type=tmpfs,destination=/data \
    -e AWS_ACCESS_KEY_ID=$SPIKE_S3_ACCESS -e AWS_SECRET_ACCESS_KEY=$SPIKE_S3_SECRET \
    "$SWFS_IMAGE" mini -dir=/data -ip=127.0.0.1 >/dev/null
  "$W/spike" s3 -label seaweedfs -endpoint http://127.0.0.1:23872 -container $P-seaweedfs || true
  docker rm -f -v $P-seaweedfs >/dev/null

  echo "### S3: RustFS"
  export SPIKE_STARTED=$(now)
  docker run -d --name $P-rustfs -p 127.0.0.1:23873:9000 --mount type=tmpfs,destination=/data,tmpfs-mode=1777 \
    -e RUSTFS_ACCESS_KEY=$SPIKE_S3_ACCESS -e RUSTFS_SECRET_KEY=$SPIKE_S3_SECRET "$RUSTFS_IMAGE" >/dev/null
  "$W/spike" s3 -label rustfs -endpoint http://127.0.0.1:23873 -container $P-rustfs || true
  docker rm -f -v $P-rustfs >/dev/null

  echo "### S3: Adobe S3Mock"
  export SPIKE_STARTED=$(now)
  docker run -d --name $P-s3mock -p 127.0.0.1:23874:9090 "$S3MOCK_IMAGE" >/dev/null
  "$W/spike" s3 -label s3mock -endpoint http://127.0.0.1:23874 -container $P-s3mock || true
  docker rm -f -v $P-s3mock >/dev/null
}

for c in $CASES; do "run_$c"; done
