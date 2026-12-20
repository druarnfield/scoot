#!/usr/bin/env bash
# Issue #178, on a GitHub runner only: Microsoft's ODBC driver and bcp, and
# the Python packages in a virtual environment put first on the PATH.
set -eux
cd "$(dirname "${BASH_SOURCE[0]}")"
if ! sudo ACCEPT_EULA=Y apt-get install -y msodbcsql18 mssql-tools18 unixodbc-dev; then
  curl -fsSL https://packages.microsoft.com/keys/microsoft.asc | sudo gpg --dearmor --yes -o /usr/share/keyrings/microsoft-prod.gpg
  echo "deb [arch=amd64 signed-by=/usr/share/keyrings/microsoft-prod.gpg] https://packages.microsoft.com/ubuntu/24.04/prod noble main" | sudo tee /etc/apt/sources.list.d/scoot-mssql.list
  sudo apt-get update
  sudo ACCEPT_EULA=Y apt-get install -y msodbcsql18 mssql-tools18 unixodbc-dev
fi
python3 -m venv .venv
.venv/bin/pip install --quiet -r requirements.txt
.venv/bin/pip list | grep -i -E "duckdb|pyodbc|pymssql|oracledb|pandas|sqlalchemy"
/opt/mssql-tools18/bin/bcp -v
if [ -n "${GITHUB_PATH:-}" ]; then
  echo "$PWD/.venv/bin" >>"$GITHUB_PATH"
  echo /opt/mssql-tools18/bin >>"$GITHUB_PATH"
fi
