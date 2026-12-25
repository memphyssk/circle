# Compile the original Mac/IconMaker.swift geometry into the ICNS asset.
from pathlib import Path
from ctypes import CDLL, c_void_p, c_int, c_char_p, c_double
import struct
r=CDLL('librsvg-2.so.2')
c=CDLL('libcairo.so.2')
def fn(lib, name, returntype, *argtypes):
 f=getattr(lib,name)
 f.restype=returntype;f.argtypes=argtypes
 return f
p=c_void_p
svg=fn(r,'rsvg_handle_new_from_file',p,c_char_p,p)(b'Circle.svg',None)
def png(size):
 path=Path(f'app-icon-{size}.png')
 s=fn(c,'cairo_image_surface_create',p,c_int,c_int,c_int)(0,size,size)
 cr=fn(c,'cairo_create',p,p)(s)
 fn(c,'cairo_scale',None,p,c_double,c_double)(cr,size/1024,size/1024)
 assert fn(r,'rsvg_handle_render_cairo',c_int,p,p)(svg,cr)
 assert fn(c,'cairo_surface_write_to_png',c_int,p,c_char_p)(s,bytes(path))==0
 fn(c,'cairo_destroy',None,p)(cr)
 fn(c,'cairo_surface_destroy',None,p)(s)
 return path.read_bytes()
def record(tag,data):
 return struct.pack('>4sI',tag.encode(),len(data)+8)+data
images={n:png(n) for n in (16,32,64,128,256,512,1024)}
sizes=[('icp4',16),('icp5',32),('icp6',64),('ic07',128),('ic08',256),('ic09',512),('ic10',1024),('ic11',32),('ic12',64),('ic13',256),('ic14',512)]
Path('Circle.icns').write_bytes(record('icns',b''.join(record(t,images[n]) for t,n in sizes)))
from PIL import Image
with Image.open('Circle.icns') as icon:
 assert icon.size==(1024,1024)
 icon.verify()
