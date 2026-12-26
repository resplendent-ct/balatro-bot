"""Build the isolated runner from the release simulator, without any live bridge."""
from pathlib import Path
import shutil, subprocess, os, tempfile, hashlib
root=Path(__file__).resolve().parent
dst=root.parent/'release-offline-fixed'
src=root.parent/'v411'
omit={'main.go','live.go','mock.go','recovery.go'}
def run(*argv):
    subprocess.run(argv,cwd=wd,check=True,env=dict(os.environ,CGO_ENABLED='0',GOENV='off',GOWORK='off',GOPROXY='off',GOTOOLCHAIN='local'))
if __name__=='__main__':
    dst.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory() as d:
        wd=Path(d)
        for f in src.glob('*.go'):
            if f.name not in omit and not f.name.endswith('_test.go'):
                shutil.copyfile(f,wd/f.name)
        shutil.copyfile(src/'go.mod',wd/'go.mod')
        for f in root.glob('*.go'):
            shutil.copyfile(f,wd/f.name)
        flags=['-buildvcs=false','-trimpath']
        run('go','test',*flags,'-count=1','-timeout=5m','.')
        exe=dst/'rules-runner'
        run('go','build',*flags,'-ldflags=-s -w','-o',str(exe),'.')
        deps=subprocess.check_output(['go','list','-deps','-f','{{.Standard}} {{.ImportPath}}','.'],cwd=wd,env=dict(os.environ,CGO_ENABLED='0',GOENV='off',GOWORK='off',GOPROXY='off',GOTOOLCHAIN='local')).decode().splitlines()
        for line in deps:
            std,pkg=line.split()
            assert (std=='true' or pkg=='balatrobot') and not (pkg=='net' or pkg.startswith(('net/','os/exec','plugin','runtime/cgo'))),pkg
        (dst/'dependencies.txt').write_text('\n'.join(sorted(deps))+'\n')
        def sha(f):return hashlib.sha256(f.read_bytes()).hexdigest()
        manifest=[sha(p)+'  '+p.name for p in sorted(wd.glob('*.go'))]
        (dst/'sources.txt').write_text('\n'.join(manifest)+'\n')
        print(sha(exe),exe.name,len(deps)-1,'Go standard library packages, no networking or process launch')
