
-- settings
SELECT current_setting('autoinstall_known_extensions') ai, current_setting('autoload_known_extensions') al, current_setting('extension_directory') ed
-- extensions
SELECT extension_name, loaded, installed, install_mode FROM duckdb_extensions() ORDER BY 1
