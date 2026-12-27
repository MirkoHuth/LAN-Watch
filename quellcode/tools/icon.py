# Zeichnet das Programmsymbol: das Adernpaar von Net Watch mit vier Geräten daran.
import math,sys
from PIL import Image,ImageDraw
def draw(n):
    k=4 if n>64 else 8;N=n*k;im=Image.new('RGBA',(N,N));d=ImageDraw.Draw(im)
    d.rounded_rectangle((0,0,N-1,N-1),N*.2,fill='#1b2a33')
    big=n>24;w=N*(.1 if big else .14);r=N*(.095 if big else .12);y0=N*.5
    pts=lambda s:[(N*(.14+.72*i/200),y0+s*N*.15*math.sin(i/200*math.pi*2)) for i in range(201)]
    dot=lambda x,y,q,c:d.ellipse((x-q,y-q,x+q,y+q),fill=c)
    if big:
        for x,y in((.5,.17),(.5,.83)):
            d.line((N*.5,y0,N*x,N*y),fill='#5d727e',width=int(N*.045))
    for p,c in((pts(-1),'#4a94db'),(pts(1),'#e07f22')):
        for x,y in p:dot(x,y,w/2,c)
    for x,y in pts(-1)[100:]:dot(x,y,w/2,'#4a94db')
    for x,y in((.15,.5),(.85,.5))+(((.5,.17),(.5,.83)) if big else ()):dot(N*x,N*y,r*1.25,'#1b2a33');dot(N*x,N*y,r,'#eef3f5')
    return im.resize((n,n),Image.LANCZOS)
S=[256,128,64,48,32,24,20,16];im=[draw(n) for n in S];im[0].save(sys.argv[1],append_images=im[1:],sizes=[(n,n) for n in S]);im[0].save(sys.argv[2])
