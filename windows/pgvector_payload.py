"""Compile pgvector against exactly the PostgreSQL shipped in the installer."""
import os
from pathlib import Path
import shutil
import subprocess
import tarfile


def compiler_environment():
    if shutil.which('cl') and shutil.which('nmake') and os.environ.get('VSCMD_ARG_TGT_ARCH') == 'x64':
        return os.environ.copy()
    vswhere = Path(os.environ.get('ProgramFiles(x86)', r'C:\Program Files (x86)')) / 'Microsoft Visual Studio/Installer/vswhere.exe'
    installation = subprocess.check_output([str(vswhere), '-latest', '-products', '*',
        '-requires', 'Microsoft.VisualStudio.Component.VC.Tools.x86.x64', '-property', 'installationPath'], text=True).strip()
    if not installation:
        raise RuntimeError('Visual Studio x64 C++ build tools are required for the pgvector payload')
    script = Path(installation) / 'VC/Auxiliary/Build/vcvars64.bat'
    # Pass cmd's command as a raw string: list2cmdline escapes the nested quotes
    # with backslashes, which cmd treats as literal characters in the batch path.
    # /s strips the enclosing command quotes while retaining the quoted path.
    lines = subprocess.check_output(f'cmd /d /s /c "call "{script}" >nul && set"', text=True)
    result = os.environ.copy()
    for line in lines.splitlines():
        key, separator, value = line.partition('=')
        if separator and key:
            result[key.upper()] = value
    return result


def bundle(out, payload, source):
    if os.name != 'nt':
        raise RuntimeError('PostgreSQL + pgvector must be built on Windows with x64 C++ tools; cross-build cannot validate this DLL')
    build = out / 'pgvector-build'
    shutil.rmtree(build, ignore_errors=True)
    build.mkdir(parents=True)
    with tarfile.open(source) as archive:
        archive.extractall(build, filter='data')
    pgroot = payload / 'postgres'
    try:
        environment = compiler_environment()
        nmake = shutil.which('nmake', path=environment.get('PATH'))
        if not nmake:
            raise RuntimeError('MSVC nmake was not found')
        subprocess.run([nmake, '/F', 'Makefile.win', f'PGROOT={pgroot}', 'install'],
            cwd=build / 'pgvector-0.8.1', env=environment, check=True)
        if not (pgroot / 'lib/vector.dll').is_file() or not (pgroot / 'share/extension/vector.control').is_file():
            raise RuntimeError('PostgreSQL pgvector extension was not installed')
        shutil.copy2(build / 'pgvector-0.8.1/LICENSE', pgroot / 'pgvector-LICENSE')
    finally:
        # Headers are needed only on the build host, never in the installer.
        shutil.rmtree(pgroot / 'include', ignore_errors=True)
