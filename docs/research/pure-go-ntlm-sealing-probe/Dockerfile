FROM ubuntu:24.04
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends build-essential libkrb5-dev gss-ntlmssp && rm -rf /var/lib/apt/lists/*
COPY acceptor.c /
RUN gcc -O0 -Wall -o /acceptor /acceptor.c -lgssapi_krb5
ENV NTLM_USER_FILE=/creds
RUN printf 'TESTDOM:probeuser:probepass\n' > /creds && chmod 600 /creds
