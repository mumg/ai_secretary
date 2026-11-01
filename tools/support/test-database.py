#!/usr/bin/env python3
"""Run fixed diagnostic queries against an isolated, migrated synthetic database."""
from pathlib import Path
import os
import subprocess
import time

ROOT = Path(__file__).resolve().parents[2]
name = f'ai-secretary-support-test-{os.getpid()}'
try:
    subprocess.run(['docker', 'run', '--rm', '-d', '--name', name, '-e', 'POSTGRES_USER=improver',
                    '-e', 'POSTGRES_PASSWORD=synthetic-support-password', '-e', 'POSTGRES_DB=improver',
                    '-e', 'POSTGRES_INITDB_ARGS=--encoding=UTF8 --locale=en_US.utf8',
                    '-p', '127.0.0.1::5432', 'pgvector/pgvector:pg17@sha256:ac08538c6f8b9904c33c8224c5e5706dbe760aca29db1d096972b4052c22a75d'], check=True, stdout=subprocess.DEVNULL)
    for _ in range(30):
        # The image's temporary init server accepts Unix sockets and then
        # exits. TCP readiness identifies the final server, avoiding that race.
        ready = subprocess.run(['docker','exec',name,'pg_isready','-h','127.0.0.1','-U','improver'], capture_output=True)
        if ready.returncode == 0: break
        time.sleep(1)
    else: raise RuntimeError('Test database did not start')
    port = subprocess.check_output(['docker','port',name,'5432/tcp'],text=True).strip().rsplit(':',1)[1]
    subprocess.run(['docker','exec',name,'psql','-U','improver','-d','improver','-v','ON_ERROR_STOP=1','-c','CREATE EXTENSION pg_trgm;'],check=True)
    folded = subprocess.check_output(['docker','exec',name,'psql','-U','improver','-d','improver','-Atqc',"SELECT lower('Таблица');"],text=True).strip()
    if folded != 'таблица': raise RuntimeError('Test database requires a Cyrillic-capable UTF8 locale')
    # Core tests create and drop their own schemas. Run them before public
    # application migrations, so no test can accidentally inherit public tables.
    subprocess.run(['go','test','-race','./internal/server','-run',
                    '^Test(MTSLinkAuthorizationReset|PluginDiagnostic|OldPluginReceivesCommonDiagnostic)', '-count=1'],
                   cwd=ROOT/'backend',env={**os.environ,
                   'TEST_DATABASE_URL':f'postgres://improver:synthetic-support-password@127.0.0.1:{port}/improver?sslmode=disable'},check=True)
    migrations = sorted((ROOT/'backend/internal/store/migrations').glob('*.sql'))
    # Rebuild real historical schemas rather than changing only their version
    # label. The container is owned by this process and contains synthetic data.
    for revision in range(92, int(migrations[-1].stem) + 1):
        sql = ["SET client_min_messages TO WARNING; BEGIN; DROP SCHEMA public CASCADE; CREATE SCHEMA public;",
               "CREATE EXTENSION pg_trgm WITH SCHEMA public;",
               "CREATE TABLE alembic_version(version_num varchar(32) PRIMARY KEY);"]
        sql.extend(path.read_text(encoding='utf-8') for path in migrations if int(path.stem) <= revision)
        sql.append(f"INSERT INTO alembic_version VALUES ('{revision:04d}');")
        sql.append(f"INSERT INTO database_schema_version(id,version,revision) VALUES (1,{revision},'{revision:04d}') ON CONFLICT(id) DO UPDATE SET version=excluded.version,revision=excluded.revision;")
        sql.append("CREATE TABLE support_fixture_marker(id text); INSERT INTO support_fixture_marker VALUES ('synthetic-support-fixture'); COMMIT;")
        subprocess.run(['docker','exec','-i',name,'psql','-X','-q','-U','improver','-d','improver','-v','ON_ERROR_STOP=1'],
                       input='\n'.join(sql),text=True,check=True)
        print(f'Checking support diagnostics against actual schema {revision:04d}', flush=True)
        subprocess.run(['go','test','-race','./internal/support','-run','^TestDiagnosticQueriesAgainstSyntheticDatabase$','-count=1'],
                       cwd=ROOT/'platforms/windows',env={**os.environ,'SUPPORT_TEST_DATABASE_PORT':port},check=True)
finally:
    subprocess.run(['docker','rm','-f',name],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
