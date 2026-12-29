"""Embed the bundled PAIR icon in the four existing unsigned Electron icon slots."""
import struct

def embed(root):
    ico = (root / 'pair.ico').read_bytes()
    exe = root / 'PAIR.exe'
    buf = bytearray(exe.read_bytes())
    def word(i): return struct.unpack_from('<H', buf, i)[0]
    def dword(i): return struct.unpack_from('<I', buf, i)[0]
    pe = dword(60)
    opt = pe + 24
    assert buf[pe:pe+4] == b'PE\0\0' and word(opt) == 0x20b
    assert not dword(opt+144) and not dword(opt+148) and not dword(opt+64)
    rva = dword(opt+128)
    sections = opt + word(pe+20)
    section, = [s for s in range(sections, sections+40*word(pe+6), 40) if dword(s+12)==rva]
    base = dword(section+20)
    def leaves(directory):
        count = word(directory+12)+word(directory+14)
        for i in range(directory+16, directory+16+count*8, 8):
            key, val = dword(i), dword(i+4)
            if val >> 31:
                for keys, leaf in leaves(base+(val & 0x7fffffff)):
                    yield (key,)+keys, leaf
            else:
                yield (key,), base+val
    resources = dict(leaves(base))
    def offset(leaf): return base+dword(leaf)-rva
    group, = [leaf for key,leaf in resources.items() if key[0]==14]
    pos = offset(group)
    assert dword(group+4)==62 and word(pos+4)==4
    icons = sorted(leaf for key,leaf in resources.items() if key[0]==3)
    assert len(icons)==4
    start = offset(icons[0])
    end = offset(icons[-1])+dword(icons[-1]+4)
    assert all(offset(a)+dword(a+4)==offset(b) for a,b in zip(icons,icons[1:]))
    assert all(leaf in icons or offset(leaf)>=end or offset(leaf)+dword(leaf+4)<=start for leaf in resources.values())
    cursor = start
    for j,size in enumerate([16,24,48,0]):
        entry = pos+6+j*14
        ident = word(entry+12)
        leaf, = [v for k,v in resources.items() if k[:2]==(3,ident)]
        n,src,hdr = min((int.from_bytes(ico[i+8:i+12],'little'),int.from_bytes(ico[i+12:i+16],'little'),ico[i:i+12])
                        for i in range(6,6+16*int.from_bytes(ico[4:6],'little'),16) if ico[i]==ico[i+1]==size)
        assert cursor+n<=end and src+n<=len(ico)
        buf[entry:entry+12] = hdr
        struct.pack_into('<II',buf,leaf,cursor-base+rva,n)
        buf[cursor:cursor+n] = ico[src:src+n]
        cursor = (cursor+n+3)&~3
    buf[cursor:end] = bytes(end-cursor)
    exe.write_bytes(buf)
