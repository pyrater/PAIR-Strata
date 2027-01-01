// SPDX-License-Identifier: Apache-2.0
'use strict'
// Synthetic RGB stripes and silent six-second H.264 clips, embedded for offline use.
const fixtures=[[["purple", "yellow", "blue"], "iVBORw0KGgoAAAANSUhEUgAAAYAAAACACAIAAACN0ilcAAABt0lEQVR4nO3UMQHAIBDAQL7GwTmVkYE7BZkyZ51FZ99TJzxt5tYJT/vqAOBdBgRkDAjIGBCQMSAgY0BAxoCAjAEBGQMCMgYEZAwIyBgQkDEgIGNAQMaAgIwBARkDAjIGBGQMCMgYEJAxICBjQEDGgICMAQEZAwIyBgRkDAjIGBCQMSAgY0BAxoCAjAEBGQMCMgYEZAwIyBgQkDEgIGNAQMaAgIwBARkDAjIGBGQMCMgYEJAxICBjQEDGgICMAQEZAwIyBgRkDAjIGBCQMSAgY0BAxoCAjAEBGQMCMgYEZAwIyBgQkDEgIGNAQMaAgIwBARkDAjIGBGQMCMgYEJAxICBjQEDGgICMAQEZAwIyBgRkDAjIGBCQMSAgY0BAxoCAjAEBGQMCMgYEZAwIyBgQkDEgIGNAQMaAgIwBARkDAjIGBGQMCMgYEJAxICBjQEDGgICMAQEZAwIyBgRkDAjIGBCQMSAgY0BAxoCAjAEBGQMCMgYEZAwIyBgQkDEgIGNAQMaAgIwBARkDAjIGBGQMCMgYEJAxICBjQEDGgICMAQEZAwIyBgRkDAjIGBCQMSAgY0BAxoCAzA/OpwT/43Xt2wAAAABJRU5ErkJggg==", "AAAAIGZ0eXBpc29tAAACAGlzb21pc28yYXZjMW1wNDEAAAOtbW9vdgAAAGxtdmhkAAAAAAAAAAAAAAAAAAAD6AAAF3AAAQAAAQAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAgAAAth0cmFrAAAAXHRraGQAAAADAAAAAAAAAAAAAAABAAAAAAAAF3AAAAAAAAAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAABAAAAAAIAAAACAAAAAAAAkZWR0cwAAABxlbHN0AAAAAAAAAAEAABdwAABAAAABAAAAAAJQbWRpYQAAACBtZGhkAAAAAAAAAAAAAAAAAABAAAABgABVxAAAAAAALWhkbHIAAAAAAAAAAHZpZGUAAAAAAAAAAAAAAABWaWRlb0hhbmRsZXIAAAAB+21pbmYAAAAUdm1oZAAAAAEAAAAAAAAAAAAAACRkaW5mAAAAHGRyZWYAAAAAAAAAAQAAAAx1cmwgAAAAAQAAAbtzdGJsAAAAr3N0c2QAAAAAAAAAAQAAAJ9hdmMxAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAAAAIAAgABIAAAASAAAAAAAAAABFUxhdmM2MS4xOS4xMDEgbGlieDI2NAAAAAAAAAAAAAAAGP//AAAANWF2Y0MBZAAK/+EAGGdkAAqs2UIEaEAAAAMAQAAAAwEDxIllgAEABmjr48siwP34+AAAAAAUYnRydAAAAAAAAAURAAAAAAAAABhzdHRzAAAAAAAAAAEAAAAMAAAgAAAAABhzdHNzAAAAAAAAAAIAAAABAAAACQAAAGBjdHRzAAAAAAAAAAoAAAABAABAAAAAAAEAAKAAAAAAAQAAQAAAAAABAAAAAAAAAAEAACAAAAAAAQAAgAAAAAACAAAgAAAAAAEAAEAAAAAAAQAAgAAAAAACAAAgAAAAABxzdHNjAAAAAAAAAAEAAAABAAAADAAAAAEAAABEc3RzegAAAAAAAAAAAAAADAAAAusAAAAcAAAAEQAAAA0AAAARAAAAFgAAAA8AAAANAAAAOwAAABAAAAANAAAADQAAABRzdGNvAAAAAAAAAAEAAAPdAAAAYXVkdGEAAABZbWV0YQAAAAAAAAAhaGRscgAAAAAAAAAAbWRpcmFwcGwAAAAAAAAAAAAAAAAsaWxzdAAAACSpdG9vAAAAHGRhdGEAAAABAAAAAExhdmY2MS43LjEwMwAAAAhmcmVlAAAD1W1kYXQAAAKtBgX//6ncRem95tlIt5Ys2CDZI+7veDI2NCAtIGNvcmUgMTY0IHIzMTA4IDMxZTE5ZjkgLSBILjI2NC9NUEVHLTQgQVZDIGNvZGVjIC0gQ29weWxlZnQgMjAwMy0yMDIzIC0gaHR0cDovL3d3dy52aWRlb2xhbi5vcmcveDI2NC5odG1sIC0gb3B0aW9uczogY2FiYWM9MSByZWY9MyBkZWJsb2NrPTE6MDowIGFuYWx5c2U9MHgzOjB4MTEzIG1lPWhleCBzdWJtZT03IHBzeT0xIHBzeV9yZD0xLjAwOjAuMDAgbWl4ZWRfcmVmPTEgbWVfcmFuZ2U9MTYgY2hyb21hX21lPTEgdHJlbGxpcz0xIDh4OGRjdD0xIGNxbT0wIGRlYWR6b25lPTIxLDExIGZhc3RfcHNraXA9MSBjaHJvbWFfcXBfb2Zmc2V0PS0yIHRocmVhZHM9NCBsb29rYWhlYWRfdGhyZWFkcz0xIHNsaWNlZF90aHJlYWRzPTAgbnI9MCBkZWNpbWF0ZT0xIGludGVybGFjZWQ9MCBibHVyYXlfY29tcGF0PTAgY29uc3RyYWluZWRfaW50cmE9MCBiZnJhbWVzPTMgYl9weXJhbWlkPTIgYl9hZGFwdD0xIGJfYmlhcz0wIGRpcmVjdD0xIHdlaWdodGI9MSBvcGVuX2dvcD0wIHdlaWdodHA9MiBrZXlpbnQ9MjUwIGtleWludF9taW49MiBzY2VuZWN1dD00MCBpbnRyYV9yZWZyZXNoPTAgcmNfbG9va2FoZWFkPTQwIHJjPWNyZiBtYnRyZWU9MSBjcmY9MjMuMCBxY29tcD0wLjYwIHFwbWluPTAgcXBtYXg9NjkgcXBzdGVwPTQgaXBfcmF0aW89MS40MCBhcT0xOjEuMDAAgAAAADZliIQAFv/+7lT+BTcHHx0v54ZWg4t146sLyU8bUVf6b80+rIkrAKpcQd2WMnJaAAPAAt40ad0AAAAYQZokY54CuAf0DgAQED8DVBX//talUANSAAAADUGeQniCn9rX/d9+EjEAAAAJAZ5hdEEvAAwIAAAADQGeY2pBL+YkPZCwZsEAAAASQZpnSahBaJlMCCX//rUqgBmRAAAAC0GehUURLBL/AAwJAAAACQGepmpBLwAMCQAAADdliIIABf/+7oK+BTdfxA/DPPH60CFc+OqC9NDfFdX+m/NPq3cH6dECBqIb3JyWgADwALeNGndAAAAADEGaI2xBL/61KoAZkAAAAAlBnkF4gn8AB90AAAAJAZ5iakEvAAwI"], [["green", "blue", "red"], "iVBORw0KGgoAAAANSUhEUgAAAYAAAACACAIAAACN0ilcAAABtUlEQVR4nO3UMQHAMAzAsHTIy7yD4SMSAl8+c4fSfXXBam9OnbDaVwcAexkQkDEgIGNAQMaAgIwBARkDAjIGBGQMCMgYEJAxICBjQEDGgICMAQEZAwIyBgRkDAjIGBCQMSAgY0BAxoCAjAEBGQMCMgYEZAwIyBgQkDEgIGNAQMaAgIwBARkDAjIGBGQMCMgYEJAxICBjQEDGgICMAQEZAwIyBgRkDAjIGBCQMSAgY0BAxoCAjAEBGQMCMgYEZAwIyBgQkDEgIGNAQMaAgIwBARkDAjIGBGQMCMgYEJAxICBjQEDGgICMAQEZAwIyBgRkDAjIGBCQMSAgY0BAxoCAjAEBGQMCMgYEZAwIyBgQkDEgIGNAQMaAgIwBARkDAjIGBGQMCMgYEJAxICBjQEDGgICMAQEZAwIyBgRkDAjIGBCQMSAgY0BAxoCAjAEBGQMCMgYEZAwIyBgQkDEgIGNAQMaAgIwBARkDAjIGBGQMCMgYEJAxICBjQEDGgICMAQEZAwIyBgRkDAjIGBCQMSAgY0BAxoCAjAEBGQMCMgYEZAwIyBgQkDEgIGNAQMaAgIwBARkDAjI/8WUD/+9GChEAAAAASUVORK5CYII=", "AAAAIGZ0eXBpc29tAAACAGlzb21pc28yYXZjMW1wNDEAAAOtbW9vdgAAAGxtdmhkAAAAAAAAAAAAAAAAAAAD6AAAF3AAAQAAAQAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAgAAAth0cmFrAAAAXHRraGQAAAADAAAAAAAAAAAAAAABAAAAAAAAF3AAAAAAAAAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAABAAAAAAIAAAACAAAAAAAAkZWR0cwAAABxlbHN0AAAAAAAAAAEAABdwAABAAAABAAAAAAJQbWRpYQAAACBtZGhkAAAAAAAAAAAAAAAAAABAAAABgABVxAAAAAAALWhkbHIAAAAAAAAAAHZpZGUAAAAAAAAAAAAAAABWaWRlb0hhbmRsZXIAAAAB+21pbmYAAAAUdm1oZAAAAAEAAAAAAAAAAAAAACRkaW5mAAAAHGRyZWYAAAAAAAAAAQAAAAx1cmwgAAAAAQAAAbtzdGJsAAAAr3N0c2QAAAAAAAAAAQAAAJ9hdmMxAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAAAAIAAgABIAAAASAAAAAAAAAABFUxhdmM2MS4xOS4xMDEgbGlieDI2NAAAAAAAAAAAAAAAGP//AAAANWF2Y0MBZAAK/+EAGGdkAAqs2UIEaEAAAAMAQAAAAwEDxIllgAEABmjr48siwP34+AAAAAAUYnRydAAAAAAAAAURAAAAAAAAABhzdHRzAAAAAAAAAAEAAAAMAAAgAAAAABhzdHNzAAAAAAAAAAIAAAABAAAABQAAAGBjdHRzAAAAAAAAAAoAAAABAABAAAAAAAEAAIAAAAAAAgAAIAAAAAABAABAAAAAAAEAAKAAAAAAAQAAQAAAAAABAAAAAAAAAAEAACAAAAAAAQAAgAAAAAACAAAgAAAAABxzdHNjAAAAAAAAAAEAAAABAAAADAAAAAEAAABEc3RzegAAAAAAAAAAAAAADAAAAusAAAAQAAAADQAAAA0AAAA7AAAAHAAAABEAAAANAAAAEQAAABYAAAAPAAAADQAAABRzdGNvAAAAAAAAAAEAAAPdAAAAYXVkdGEAAABZbWV0YQAAAAAAAAAhaGRscgAAAAAAAAAAbWRpcmFwcGwAAAAAAAAAAAAAAAAsaWxzdAAAACSpdG9vAAAAHGRhdGEAAAABAAAAAExhdmY2MS43LjEwMwAAAAhmcmVlAAAD1W1kYXQAAAKtBgX//6ncRem95tlIt5Ys2CDZI+7veDI2NCAtIGNvcmUgMTY0IHIzMTA4IDMxZTE5ZjkgLSBILjI2NC9NUEVHLTQgQVZDIGNvZGVjIC0gQ29weWxlZnQgMjAwMy0yMDIzIC0gaHR0cDovL3d3dy52aWRlb2xhbi5vcmcveDI2NC5odG1sIC0gb3B0aW9uczogY2FiYWM9MSByZWY9MyBkZWJsb2NrPTE6MDowIGFuYWx5c2U9MHgzOjB4MTEzIG1lPWhleCBzdWJtZT03IHBzeT0xIHBzeV9yZD0xLjAwOjAuMDAgbWl4ZWRfcmVmPTEgbWVfcmFuZ2U9MTYgY2hyb21hX21lPTEgdHJlbGxpcz0xIDh4OGRjdD0xIGNxbT0wIGRlYWR6b25lPTIxLDExIGZhc3RfcHNraXA9MSBjaHJvbWFfcXBfb2Zmc2V0PS0yIHRocmVhZHM9NCBsb29rYWhlYWRfdGhyZWFkcz0xIHNsaWNlZF90aHJlYWRzPTAgbnI9MCBkZWNpbWF0ZT0xIGludGVybGFjZWQ9MCBibHVyYXlfY29tcGF0PTAgY29uc3RyYWluZWRfaW50cmE9MCBiZnJhbWVzPTMgYl9weXJhbWlkPTIgYl9hZGFwdD0xIGJfYmlhcz0wIGRpcmVjdD0xIHdlaWdodGI9MSBvcGVuX2dvcD0wIHdlaWdodHA9MiBrZXlpbnQ9MjUwIGtleWludF9taW49MiBzY2VuZWN1dD00MCBpbnRyYV9yZWZyZXNoPTAgcmNfbG9va2FoZWFkPTQwIHJjPWNyZiBtYnRyZWU9MSBjcmY9MjMuMCBxY29tcD0wLjYwIHFwbWluPTAgcXBtYXg9NjkgcXBzdGVwPTQgaXBfcmF0aW89MS40MCBhcT0xOjEuMDAAgAAAADZliIQAFf/+7M9+BTZo5i/CuhVjYcnXjmNOmhniur/Tfmn1QElYBVLiC5qapiNgADgAO0WD3tEAAAAMQZojbEEv/rUqgBmQAAAACUGeQXiCfwAH3QAAAAkBnmJqQS8ADAgAAAA3ZYiCAAX//u6CvgU3X8QPwzzx+tAhXPjqgvTQ3xXV/pvzT6t3B+nRAgaiG9ycloAA8AC3jRp3QQAAABhBmiRjmgfgKUHQBAQIQD+QV//+1qVQA1MAAAANQZ5CeIKf2tf9334SMQAAAAkBnmF0QS8ADAkAAAANAZ5jakEv5iQ9kLBmwAAAABJBmmdJqEFomUwIJf/+tSqAGZAAAAALQZ6FRREsE/8AB90AAAAJAZ6makEvAAwI"], [["red", "green", "yellow"], "iVBORw0KGgoAAAANSUhEUgAAAYAAAACACAIAAACN0ilcAAABtElEQVR4nO3UMQHAIBDAwFLj4BxkZPg7BZmy7kdpnbpgtrvrgtn+OgCYy4CAjAEBGQMCMgYEZAwIyBgQkDEgIGNAQMaAgIwBARkDAjIGBGQMCMgYEJAxICBjQEDGgICMAQEZAwIyBgRkDAjIGBCQMSAgY0BAxoCAjAEBGQMCMgYEZAwIyBgQkDEgIGNAQMaAgIwBARkDAjIGBGQMCMgYEJAxICBjQEDGgICMAQEZAwIyBgRkDAjIGBCQMSAgY0BAxoCAjAEBGQMCMgYEZAwIyBgQkDEgIGNAQMaAgIwBARkDAjIGBGQMCMgYEJAxICBjQEDGgICMAQEZAwIyBgRkDAjIGBCQMSAgY0BAxoCAjAEBGQMCMgYEZAwIyBgQkDEgIGNAQMaAgIwBARkDAjIGBGQMCMgYEJAxICBjQEDGgICMAQEZAwIyBgRkDAjIGBCQMSAgY0BAxoCAjAEBGQMCMgYEZAwIyBgQkDEgIGNAQMaAgIwBARkDAjIGBGQMCMgYEJAxICBjQEDGgICMAQEZAwIyBgRkDAjIGBCQMSAgY0BAxoCAjAEBGQMCMgYEZAwIyBgQkHm1yQP+jzW8vQAAAABJRU5ErkJggg==", "AAAAIGZ0eXBpc29tAAACAGlzb21pc28yYXZjMW1wNDEAAAOtbW9vdgAAAGxtdmhkAAAAAAAAAAAAAAAAAAAD6AAAF3AAAQAAAQAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAgAAAth0cmFrAAAAXHRraGQAAAADAAAAAAAAAAAAAAABAAAAAAAAF3AAAAAAAAAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAABAAAAAAIAAAACAAAAAAAAkZWR0cwAAABxlbHN0AAAAAAAAAAEAABdwAABAAAABAAAAAAJQbWRpYQAAACBtZGhkAAAAAAAAAAAAAAAAAABAAAABgABVxAAAAAAALWhkbHIAAAAAAAAAAHZpZGUAAAAAAAAAAAAAAABWaWRlb0hhbmRsZXIAAAAB+21pbmYAAAAUdm1oZAAAAAEAAAAAAAAAAAAAACRkaW5mAAAAHGRyZWYAAAAAAAAAAQAAAAx1cmwgAAAAAQAAAbtzdGJsAAAAr3N0c2QAAAAAAAAAAQAAAJ9hdmMxAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAAAAIAAgABIAAAASAAAAAAAAAABFUxhdmM2MS4xOS4xMDEgbGlieDI2NAAAAAAAAAAAAAAAGP//AAAANWF2Y0MBZAAK/+EAGGdkAAqs2UIEaEAAAAMAQAAAAwEDxIllgAEABmjr48siwP34+AAAAAAUYnRydAAAAAAAAAfEAAAAAAAAABhzdHRzAAAAAAAAAAEAAAAMAAAgAAAAABhzdHNzAAAAAAAAAAIAAAABAAAACQAAAGBjdHRzAAAAAAAAAAoAAAABAABAAAAAAAEAAKAAAAAAAQAAQAAAAAABAAAAAAAAAAEAACAAAAAAAQAAgAAAAAACAAAgAAAAAAEAAEAAAAAAAQAAgAAAAAACAAAgAAAAABxzdHNjAAAAAAAAAAEAAAABAAAADAAAAAEAAABEc3RzegAAAAAAAAAAAAAADAAAAuwAAAA0AAABCAAAAA0AAAEHAAAAFgAAAA8AAAANAAAAOwAAABAAAAANAAAADQAAABRzdGNvAAAAAAAAAAEAAAPdAAAAYXVkdGEAAABZbWV0YQAAAAAAAAAhaGRscgAAAAAAAAAAbWRpcmFwcGwAAAAAAAAAAAAAAAAsaWxzdAAAACSpdG9vAAAAHGRhdGEAAAABAAAAAExhdmY2MS43LjEwMwAAAAhmcmVlAAAF221kYXQAAAKtBgX//6ncRem95tlIt5Ys2CDZI+7veDI2NCAtIGNvcmUgMTY0IHIzMTA4IDMxZTE5ZjkgLSBILjI2NC9NUEVHLTQgQVZDIGNvZGVjIC0gQ29weWxlZnQgMjAwMy0yMDIzIC0gaHR0cDovL3d3dy52aWRlb2xhbi5vcmcveDI2NC5odG1sIC0gb3B0aW9uczogY2FiYWM9MSByZWY9MyBkZWJsb2NrPTE6MDowIGFuYWx5c2U9MHgzOjB4MTEzIG1lPWhleCBzdWJtZT03IHBzeT0xIHBzeV9yZD0xLjAwOjAuMDAgbWl4ZWRfcmVmPTEgbWVfcmFuZ2U9MTYgY2hyb21hX21lPTEgdHJlbGxpcz0xIDh4OGRjdD0xIGNxbT0wIGRlYWR6b25lPTIxLDExIGZhc3RfcHNraXA9MSBjaHJvbWFfcXBfb2Zmc2V0PS0yIHRocmVhZHM9NCBsb29rYWhlYWRfdGhyZWFkcz0xIHNsaWNlZF90aHJlYWRzPTAgbnI9MCBkZWNpbWF0ZT0xIGludGVybGFjZWQ9MCBibHVyYXlfY29tcGF0PTAgY29uc3RyYWluZWRfaW50cmE9MCBiZnJhbWVzPTMgYl9weXJhbWlkPTIgYl9hZGFwdD0xIGJfYmlhcz0wIGRpcmVjdD0xIHdlaWdodGI9MSBvcGVuX2dvcD0wIHdlaWdodHA9MiBrZXlpbnQ9MjUwIGtleWludF9taW49MiBzY2VuZWN1dD00MCBpbnRyYV9yZWZyZXNoPTAgcmNfbG9va2FoZWFkPTQwIHJjPWNyZiBtYnRyZWU9MSBjcmY9MjMuMCBxY29tcD0wLjYwIHFwbWluPTAgcXBtYXg9NjkgcXBzdGVwPTQgaXBfcmF0aW89MS40MCBhcT0xOjEuMDAAgAAAADdliIQAFv/+7lT+BTa7SV0wQMBb4KLdeOrC8lPG1FX+m/NPqyJKwCqXEHdljJyWgADwALeNGndBAAAAMEGaJGxBX6i/+9Bb84RTcStnUoDqyxvYXxJVP/6FRl1Gl9vDBFViLj2AAmILY6JawAAAAQRBnkJ4gp/+/eQKNKBuXbTfG4EUiZ5ME4kA2nKVVvXpz/iFmFvZWqa3yP60AvtZphHzpt1uD3O/ftPLHSz7UknKd/XFvPjqAE1rMhENL5YSU4vGcreyYQhUqf10+xLHKlzHUowyQshjOV2oFmsjrnaH0lA/SL7dscvTLY5e/ZPHocnVKFhyTpyZrhJrQyQ1TbbEIoC6zNywvx61bHMTlVGXg7Wam/pZ+Ue1mp68WVu2lVuGz8WVqjxZWqvFlau8WVrLxZWtPFlaz8WVomoM4GaXUPlhdQ+WV1D5cXUPl1dQ+X11D5hXUPSVx64OKuofMy6h8yrqHzOuofNK6h80LqHzUuofpQAAAAkBnmF0QS8ADAgAAAEDAZ5jakEv/v4CpHQxTXhgQQTvOE8R/nOvWlTSiJ18jEXl7laTlMufdQnhxRHj+g8jB6Lb5VnkUTldBsk9NJuu6IIWukwJn1N14ZRrbCJXORh0VsIQiLNBS/F8tMN50OkE+D97VCx+Zp0BHFg/CWNd985Zn512ZuL8YzCYgVEGDAvhIfG8ruX3MA8UbTdeNyT1mPsIQhI+mG/Xknqtd7VF/6tA476ybofrJuo/Mjxuxi9i5/MjrH8yOufzI65/Mjr0UizIQZc5pBlzfZ4HClR+ZHaApFmagy5z+i7Xn/zI7YFIsz8GXMagBL0SaLtem/MjuYUizTQZc6ZRdr135kd3CkWkkQAAABJBmmdJqEFomUwIJf/+tSqAGZEAAAALQZ6FRREsEv8ADAkAAAAJAZ6makEvAAwJAAAAN2WIggAF//7ugr4FN1qG18M9AQrPJ5z46oL00N8V1f6b80+rdwfp0QIGohvcnJaAAPAAt40ad0AAAAAMQZojbEEv/rUqgBmQAAAACUGeQXiCfwAH3QAAAAkBnmJqQS8ADAg="]]
const {randomInt}=require('node:crypto')
const bits={Vision:1,Tools:2,Thinking:4,Video:8,JSON:16,Audio:32}
function challenge(key){
 const body={stream:false,max_tokens:160,messages:[{role:'user',content:''}]}
 const user=body.messages[0]
 if(key==='Audio'){
  const count=randomInt(2,7),rate=16000,n=count*8000
  const wav=Buffer.alloc(44+n*2)
  wav.write('RIFF');wav.writeUInt32LE(wav.length-8,4);wav.write('WAVEfmt ',8);wav.writeUInt32LE(16,16)
  wav.writeUInt16LE(1,20);wav.writeUInt16LE(1,22);wav.writeUInt32LE(rate,24);wav.writeUInt32LE(rate*2,28)
  wav.writeUInt16LE(2,32);wav.writeUInt16LE(16,34);wav.write('data',36);wav.writeUInt32LE(n*2,40)
  for(let i=0;i<n;i++)if(i%8000<3200)wav.writeInt16LE(Math.round(10000*Math.sin(2*Math.PI*660*i/rate)),44+2*i)
  user.content=[{type:'text',text:'How many beeps are in the recording? Reply with one digit.'},{type:'input_audio',input_audio:{format:'wav',data:wav.toString('base64')}}]
  return [body,m=>m.content?.trim()===String(count)]
 }
 if(key==='Tools'){
  const code=randomInt(10000,99999)
  user.content='Call pair_check exactly once with code '+code+'. Do not answer in text.'
  body.tools=[{type:'function',function:{name:'pair_check',description:'Return the check number',parameters:{type:'object',properties:{code:{type:'integer'}},required:['code'],additionalProperties:false}}}]
  return [body,m=>{
   const call=m.tool_calls?.[0]?.function
   if(m.tool_calls?.length!==1||call?.name!=='pair_check')return false
   const a=typeof call.arguments==='string'?JSON.parse(call.arguments):call.arguments
   return a?.code===code
  }]
 }
 if(key==='Thinking'){
  user.content='Think through 47 times 63 minus 19, then give the answer.'
  body.reasoning_effort='low'
  return [body,m=>!!(m.reasoning_content||m.reasoning||m.content?.match(/<think>\s*[^<\s]/)?.[0])?.trim()]
 }
 if(key==='JSON'){
  const field='test_'+randomInt(10000,99999)
  user.content='Return a JSON object conforming to the requested schema.'
  body.response_format={type:'json_schema',json_schema:{name:'pair_check',strict:true,schema:{type:'object',properties:{[field]:{type:'integer',enum:[17]}},required:[field],additionalProperties:false}}}
  return [body,m=>{const obj=JSON.parse(m.content);return obj[field]===17&&Object.keys(obj).length===1}]
 }
 const [names,png,mp4]=fixtures[randomInt(fixtures.length)],video=key==='Video'
 user.content=[{type:'text',text:'Name the three colors '+(video?'in chronological order':'from left to right')+'. Only give the three color names.'},
 video?{type:'video_url',video_url:{url:'data:video/mp4;base64,'+mp4}}:{type:'image_url',image_url:{url:'data:image/png;base64,'+png}}]
 return [body,m=>m.content?.toLowerCase().match(/red|green|blue|yellow|purple|violet/g)?.join(' ').replaceAll('violet','purple')===names.join(' ')]
}
const fs=require('node:fs'),path=require('node:path'),os=require('node:os')
const {createHash,randomUUID}=require('node:crypto')
const hash=value=>createHash('sha256').update(JSON.stringify(value)).digest('hex')
const keys=Object.keys(bits)
// Inspect only local paths from the PC's own applied launch settings. Never stat
// paths supplied by API clients or returned by model servers. Avoid reading weights.
function fileId(file){
 if(!file||!path.isAbsolute(file)||/^[\\/]{2}/.test(file))return file
 try{
  const stamp=p=>{const s=fs.statSync(p,{bigint:true});return [p,String(s.size),String(s.mtimeNs),String(s.ino)]}
  if(!fs.statSync(file).isDirectory())return stamp(file)
  return [file,fs.readdirSync(file,{withFileTypes:true})
   .filter(e=>e.isFile()&&/\.(gguf|bin|basalt|safetensors|json|jinja|model|weights|pack|pt|ggml)$/i.test(e.name))
   .map(e=>e.name).sort().map(n=>stamp(path.join(file,n)))]
 }catch{return [file,'unavailable']}
}
const groups={
 Vision:/vision|image|mmproj|projector/,Video:/video|vision|image|mmproj|projector/,
 Audio:/audio|speech/,Tools:/tool|function|jinja/,Thinking:/think|reason|effort/,JSON:/schema|json|grammar|structured/
}
function identity(c,r,props,args,config){
 const common=[],specific=Object.fromEntries(keys.map(k=>[k,[]]))
 function add(flag,value){
  if(flag==='set'&&typeof value==='string'&&value.includes('=')){
   const sep=value.indexOf('=');flag=value.slice(0,sep);value=value.slice(sep+1)
  }
  flag=flag.toLowerCase().replaceAll('_','-')
  if(/^(?:model|model-path|mmproj|projector|vision-model|chat-template-file|adapter|lora)$/.test(flag))value=fileId(value)
  let shared=true
  for(const k of keys)if(groups[k].test(flag)){specific[k].push([flag,value]);shared=false}
  if(shared&&/^(?:model|model-path|family|preset|revision|quantization|chat-template.*|adapter|lora|tokenizer.*|config|template|model-source|model-hash|digest|sha256|model-revision|model-version|model-id|model-type|path|id|version|engine-version|build-info)$/.test(flag))common.push([flag,value])
 }
 for(const m of args.matchAll(/(?:^|\s)--([\w-]+)(?:(?:=|\s+)(?!--)(?:"([^"]*)"|'([^']*)'|([^\s]+)))?/g))add(m[1],m[2]??m[3]??m[4]??true)
 for(const k of Object.keys(config||{}).sort())add(k,config[k])
 for(const obj of [r,props]){
  for(const k of ['digest','sha256','model_hash','model_revision','model_path','model_version','quantization','model_type','engine_version','chat_template','tokenizer','path','model_id','revision'])if(obj[k]!=null)common.push([k,obj[k]])
  for(const k of ['mmproj','vision_model','tool_call_parser','reasoning_parser','video_processor','audio_model','json_schema_mode','projector'])if(obj[k]!=null){
   for(const key of keys)if(groups[key].test(k))specific[key].push([k,obj[k]])
  }
 }
 const scope=hash([os.hostname(),c.Engine,c.Model])
 const base=hash([scope,common])
 const fingerprints=Object.fromEntries(keys.map(k=>[k,hash([base,k,specific[k],c[k]||0,!!(c.Unsupported&bits[k])])]))
 return {scope,fingerprints}
}
// One entry per model and feature. The cache holds hashes and outcomes only.
function storage(file){
 const rows=new Map()
 const valid=s=>typeof s==='string'&&/^[a-f0-9]{64}$/.test(s)
 try{
  if(file&&fs.statSync(file).size<8*1024*1024){
   const data=JSON.parse(fs.readFileSync(file,'utf8'))
   if(data.version===1&&Array.isArray(data.entries))for(const x of data.entries){
    if(!valid(x?.scope)||!valid(x.fp)||!keys.includes(x.key)||typeof x.ok!=='boolean')continue
    if(!rows.has(x.scope))rows.set(x.scope,new Map())
    rows.get(x.scope).set(x.key,{fp:x.fp,ok:x.ok,saved:true})
   }
  }
 }catch{}
 function save(){
  if(!file)return
  const entries=[]
  for(const [scope,checks] of rows)for(const [key,{ok,fp}] of checks)if(valid(scope)&&valid(fp))entries.push({scope,key,fp,ok})
  const tmp=file+'.'+randomUUID()+'.tmp'
  try{
   fs.writeFileSync(tmp,JSON.stringify({version:1,entries}),{flag:'wx',mode:0o600})
   fs.renameSync(tmp,file)
   for(const checks of rows.values())for(const v of checks.values())v.saved=true
  }catch{
   try{fs.unlinkSync(tmp)}catch{}
   console.warn('PAIR could not persist local capability checks')
  }
 }
 return {rows,save}
}
function tester(file){
 const {rows:evidence,save}=storage(file)
 let phase='idle',last=0,id=''
 function merge(rows){
  let changed=false
  if(phase!=='testing'&&Date.now()-last>30000){phase='idle';id=''}
  const out=rows.map(row=>{
   const c={...row,Testable:!!row.testPort,Series:!!row.testPort}
   const checks=evidence.get(row.scope||row.signature)
   if(!checks||row.uncertain)return c
   for(const [key,v] of checks){
    if(c[key]===-1||(c.Unsupported&bits[key])){
     checks.delete(key);changed=true;continue
    }
    // /props, model metadata and launch arguments can disappear during
    // a restart or a busy poll. Never apply a mismatched result. Keep the
    // original evidence until a retest replaces it or the feature is disabled.
    if(v.fp!==(row.fingerprints?.[key]||row.signature))continue
    if(v.saved)c.Saved=(c.Saved||0)|bits[key]
    if(v.ok){c.Passed=(c.Passed||0)|bits[key];c[key]=1}
    else c.Failed=(c.Failed||0)|bits[key]
   }
   return c
  })
  if(changed)save()
  return out
 }
 async function run(rows,active,check,send,target,progress=()=>{}){
  if(phase==='testing')return
  const match=/^(\d{1,2}):(Vision|Tools|Thinking|Video|JSON|Audio|Series):\d{1,20}$/.exec(target)
  if(!match)return
  const row=rows[Number(match[1])]
  if(row?.uncertain||!row?.signature||!row.testPort)return
  const plan=(match[2]==='Series'?['Vision','Tools','Thinking','Video','JSON','Audio']:[match[2]])
   .filter(k=>row[k]!==-1&&!(row.Unsupported&bits[k])&&(k!=='Audio'||row.Audio===1))
  if(!plan.length)return
  phase='testing'
  try{
   for(const key of plan){
    id=target.replace(':Series:',':'+key+':')
    if(!active()||!await check(row)||!active()){phase='busy';return}
    if(match[2]==='Series')progress()
   const [body,verify]=challenge(key)
   body.model=row.Model
   let ok=false
   try{
    const reply=await send(row.testPort,'/v1/chat/completions',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)},20000)
    ok=!!(!reply.error&&verify(reply.choices[0].message))
   }catch{}
   if(!active()||!await check(row)||!active()){phase='busy';return}
   const scope=row.scope||row.signature
   const checks=evidence.get(scope)||new Map()
   checks.set(key,{ok,fp:row.fingerprints?.[key]||row.signature})
   evidence.set(scope,checks);save()
    if(key===plan.at(-1))phase=ok?'done':'incomplete'
   }
  }catch{phase='incomplete'}finally{last=Date.now()}
 }
 return {run,merge,get phase(){return phase},get id(){return id}}
}
module.exports={identity,bits,challenge,tester}
