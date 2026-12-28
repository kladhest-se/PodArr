"""Build an unsigned private DSM alpha from a Linux amd64 bin directory."""
import json, shutil, io, pathlib, struct, sys, tarfile, tempfile, zlib
base = pathlib.Path(__file__).parent
bins = pathlib.Path(sys.argv[1])
output = pathlib.Path(sys.argv[2])
def icon(n):
    def chunk(tag, data):
        return struct.pack('>I',len(data))+tag+data+struct.pack('>I',zlib.crc32(tag+data))
    def pixel(x,y):
        if (x-.5)**2+(y-.5)**2 > .24:
            return bytes(4)
        return bytes((7,49,65,255) if any(abs(x-(.5+i*.14))<.041 and abs(y-.5)<.31-.092*abs(i) for i in range(-2,3)) else (87,221,242,255))
    raw = b''.join(bytes(1)+b''.join(pixel(x/n,y/n) for x in range(n)) for y in range(n))
    return (b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('>IIBBBBB',n,n,8,6,0,0,0))
            +chunk(b'IDAT',zlib.compress(raw))+chunk(b'IEND',b''))
with tempfile.TemporaryDirectory() as temp:
    tmp=pathlib.Path(temp)
    with tarfile.open(tmp/'package.tgz','w:gz',compresslevel=2) as tar:
        tar.add(base/'app','app')
        for n in [16,20,24,32,40,48,64,72,96,128,256]:
            data=icon(n)
            entry=tarfile.TarInfo(f'app/images/podarr-{n}.png')
            entry.size=len(data)
            tar.addfile(entry,io.BytesIO(data))
        for tool in ('ffmpeg','ffprobe'):
            script = f'#!/bin/sh\nunset LD_LIBRARY_PATH\nexec /var/packages/ffmpeg8/target/bin/{tool}8 "$@"\n'.encode()
            entry=tarfile.TarInfo('bin/'+tool)
            entry.mode=0o755
            entry.size=len(script)
            tar.addfile(entry,io.BytesIO(script))
        binary=bins/'podarr'
        with binary.open('rb') as f:
            h=f.read(20)
            if h[:5]!=b'\x7fELF\x02' or h[18:20]!=b'\x3e\x00':
                raise ValueError('Expected AMD64 ELF for podarr')
        tar.add(binary,'bin/podarr')
    for name,size in [('PACKAGE_ICON.PNG',72),('PACKAGE_ICON_256.PNG',256)]:
        (tmp/name).write_bytes(icon(size))
    user=json.loads((base/'conf/privilege').read_text())['username']
    assert json.loads((base/'conf/resource').read_text())['data-share']['shares'][0]['permission']['rw']==[user]
    with tarfile.open(output,'w') as spk:
        # DSM reads the plain-text agreement alongside INFO.
        spk.add(pathlib.Path(__file__).resolve().parents[1]/'licence.md', 'LICENSE')
        for f in [base/'INFO',base/'conf',base/'scripts',base/'WIZARD_UIFILES',*(f for f in tmp.iterdir() if f.is_file())]:
            spk.add(f,f.name)
