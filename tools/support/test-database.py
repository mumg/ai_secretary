#!/usr/bin/env python3
"""Run fixed diagnostic queries against an isolated, migrated synthetic database."""
from pathlib import Path
import os
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[2]
name = f'ai-secretary-support-test-{os.getpid()}'
try:
    subprocess.run(['docker', 'run', '--rm', '-d', '--name', name, '-e', 'POSTGRES_USER=improver',
                    '-e', 'POSTGRES_PASSWORD=synthetic-support-password', '-e', 'POSTGRES_DB=improver',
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
    # Core tests create and drop their own schemas. Run them before public
    # application migrations, so no test can accidentally inherit public tables.
    subprocess.run(['go','test','-race','./internal/server','-run',
                    '^Test(MTSLinkAuthorizationReset|PluginDiagnostic|OldPluginReceivesCommonDiagnostic)', '-count=1'],
                   cwd=ROOT/'backend',env={**os.environ,
                   'TEST_DATABASE_URL':f'postgres://improver:synthetic-support-password@127.0.0.1:{port}/improver?sslmode=disable'},check=True)
    with tempfile.TemporaryDirectory(prefix='support-synthetic-') as temporary:
        key = Path(temporary)/'key'; key.write_text('synthetic-support-master-key-0123456789')
        env = {**os.environ,'DATABASE_URL':f'postgres://improver:synthetic-support-password@127.0.0.1:{port}/improver?sslmode=disable',
               'APP_MASTER_KEY_FILE':str(key),'DATA_DIR':temporary,'GOMEMLIMIT':'512MiB','GOMAXPROCS':'2'}
        subprocess.run(['go','run','./cmd/improver','migrate'],cwd=ROOT/'backend',env=env,check=True)
    subprocess.run(['docker','exec',name,'psql','-U','improver','-d','improver','-v','ON_ERROR_STOP=1','-c',
                    "CREATE TABLE support_fixture_marker(id text); INSERT INTO support_fixture_marker VALUES ('synthetic-support-fixture');"],check=True)
    subprocess.run(['go','test','-race','./internal/support','-run','TestDiagnosticQueriesAgainstSyntheticDatabase','-count=1'],
                   cwd=ROOT/'platforms/windows',env={**os.environ,'SUPPORT_TEST_DATABASE_PORT':port},check=True)
finally:
    subprocess.run(['docker','rm','-f',name],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
