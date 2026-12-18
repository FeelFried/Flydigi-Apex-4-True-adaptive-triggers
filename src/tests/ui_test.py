import asyncio,json,os
from playwright.async_api import async_playwright
D=os.path.dirname(os.path.dirname(os.path.abspath(__file__)))+'/ui/'
r=lambda n:open(D+n,encoding='utf8').read()
open('/tmp/a4.html','w',encoding='utf8').write(r('index.html').replace('/*CSS*/',r('app.css')).replace('/*JS*/',r('lang.js')+'\n'+r('codec.js')+'\n'+r('app.js')))
FDG=open('/mnt/user-data/uploads/FlydigiSpaceStation/config/localConfig/device_k2/FC_63_91_54/my.fdg',encoding='utf-8-sig').read()
MOCK="""
window.LOG=[];window.SETS=[];window.FILES={profiles:{},backups:{}};
const E=m=>({mode:m,p:[0,0,0,0,0]}),mk=()=>({quiet:E(0),answer:0,keep:true,strong:E(0),strongAt:0,strongMs:250});
const def=()=>({on:true,kind:0,dsForce:100,dsShake:100,dsTouch:0,sense:0,glow:0,glowMs:0,lightMax:50,lightGap:15,lightIdle:false,lang:'ru',loop1:0,loop3:0,noMouse:false,dsSound:true,hapMin:10,hapMax:50,hapGain:100,hapGate:2,hapKick:25,hapSplit:false,coefL:100,coefR:100,srcL:0,srcR:0,threshold:10,min:10,max:200,freq:200,freqAuto:true,freqLow:90,freqHigh:220,start:0,stroke:0,ramp:40,grip:100,gripMin:60,rate:0,paddles:[0,0,0,0],tray:false,hide:true,mode:true,mix:[mk(),mk()],soft:{on:false,keys:Array.from({length:20},()=>({kind:0,code:0,mods:0})),left:0,right:0,sens:50,motion:0,hold:0,gyro:30,flipX:false,flipY:false}});
window.ST={slot:-1,color:'',pad:'',padErr:'Геймпад не найден.',virt:false,virtErr:'',hidden:false,hideErr:'',l:0,r:0,tl:0,tr:0,tone:0,cmds:0,fails:0,hz:0,info:{id:84,fw:'6.8.1.5',battery:80,wired:true},conn:0,xbox:true,moving:'',raw:null,keys:0};
window.PAD=null;window.CUR=0;const hx=b=>Codec.hex(b);
window.nState=async()=>structuredClone(ST);window.nConfig=async()=>def();window.nDefaults=async()=>def();window.nSet=async c=>{SETS.push(structuredClone(c))};window.nTry=async(...a)=>{LOG.push(['try',...a])};
window.nTryDS=async f=>{LOG.push(['tryds',f])};window.nFeel=async k=>{LOG.push(['feel',k])};window.nDS=async()=>{LOG.push(['nds']);ST={...ST,ds:true,virt:true,virtErr:''}};window.nMode=async m=>{LOG.push(['mode',m]);if(m==='d')setTimeout(()=>{plug()},200)};window.nAutostart=async o=>o==='on';
window.plug=()=>{ST={...ST,pad:'Apex 4',padErr:'',virt:true,hidden:true,conn:ST.conn+1,hz:500,l:120,r:40,tl:90,tr:90,tone:140,cmds:30}};
window.nJob=(id,op,x)=>{LOG.push([op,x]);setTimeout(()=>{let res=null,err='';try{
 if(op==='read'||op==='write'){const s=x.slot<0?CUR:x.slot;if(op==='write'){if(window.FAIL)throw Error('Геймпад не начал запись.');PAD[s]={cfg:x.cfg,led:x.led};FILES.backups['b'+Object.keys(FILES.backups).length]=JSON.stringify({type:'apex4-profile',v:1,cfg:x.was.cfg,led:x.was.led})}res={slot:s,active:CUR,cfg:PAD[s].cfg,led:PAD[s].led,set:{sleep:15,quick:true}}}
 else if(op==='activate')CUR=x.slot;else if(op==='active')res=CUR;else if(op==='sensors')res=3;else if(op==='key'){if(window.NOKEY)throw Error('Геймпад не сообщил о нажатии.');res=0x801}else if(op==='blink')res=true;else if(op==='light')res={gap:8,deaf:20,ok:true};else if(op==='set')res={sleep:x.sleep,quick:x.quick}}catch(e){err=e.message}__job(id,err,res)},30)};
window.nList=async k=>Object.keys(FILES[k]);window.nRead=async(k,n)=>FILES[k][n];window.nWrite=async(k,n,d)=>{FILES[k][n]=d};window.nDelete=async(k,n)=>{delete FILES[k][n]};window.nExport=async()=>true;window.nLog=async()=>'';window.FLY={found:true,running:true,off:false,driver:true,boot:false,err:''};window.nFly=async()=>({...FLY});window.nFlySet=async on=>{setTimeout(()=>{FLY=on?{found:true,running:true,off:false,driver:true,boot:false}:{found:true,running:false,off:true,driver:true,boot:true}},100)};
"""
async def main():
    async with async_playwright() as p:
        b=await p.chromium.launch();g=await b.new_page(viewport={'width':1180,'height':1500});er=[];g.on('pageerror',lambda e:er.append(str(e)));g.on('console',lambda m:er.append(m.text) if m.type=='error' else None)
        await g.add_init_script(MOCK);await g.add_init_script('window.FDG='+FDG);await g.goto('file:///tmp/a4.html');ev=g.evaluate
        await ev("PAD=FDG.map(o=>{const b=new Uint8Array(790),l=new Uint8Array(500);b[1]=3;l[1]=2;Codec.fromFdg(o,b,l);return{cfg:Codec.hex(b),led:Codec.hex(l)}})")
        nav=lambda t:g.click(f'nav >> text="{t}"');shot=lambda n:g.screenshot(path=f'/tmp/s_{n}.png')
        await g.wait_for_selector('text=Геймпад в режиме Xbox');await nav('Кнопки')
        # из режима Xbox: программа сама заходит в DInput, окно не перечитывает профиль второй раз
        await ev("JOB0=nJob;nJob=(id,op,x)=>{ST={...ST,pad:'Apex 4',visit:true,conn:ST.conn+1};setTimeout(()=>JOB0(id,op,x),150);setTimeout(()=>{ST={...ST,pad:'',visit:false}},700)}")
        await g.click('text="Прочитать настройки"');await g.wait_for_selector('h1:has-text("Кнопки")');await g.wait_for_timeout(900);assert await ev("LOG.filter(x=>x[0]=='read').length")==1 and not await ev('ST.pad')
        await g.wait_for_selector('text=Геймпад в режиме Xbox. Чтобы записать');await g.click('[data-b="4"]');s0=g.locator('.mapgrid .card:nth-child(2) select');await s0.nth(0).select_option('turbo');await shot('xbox')
        await g.click('text="Записать в геймпад"');await g.wait_for_selector('text=Записано и проверено');await g.wait_for_timeout(900);assert await g.locator('.bar').count()==0 and await ev("[LOG.filter(x=>x[0]=='read').length,LOG.filter(x=>x[0]=='write').length].join()")=='1,1'
        await g.click('.slots button:nth-child(2)');await g.wait_for_function("document.querySelector('.slots button:nth-child(2)').classList.contains('on')");await g.wait_for_timeout(900);await g.click('.slots button:nth-child(1)');await g.wait_for_function("document.querySelector('.slots button:nth-child(1)').classList.contains('on')&&!document.querySelector('.bar')");await g.wait_for_timeout(900)
        await ev("nJob=JOB0;LOG.length=0;PAD=FDG.map(o=>{const b=new Uint8Array(790),l=new Uint8Array(500);b[1]=3;l[1]=2;Codec.fromFdg(o,b,l);return{cfg:Codec.hex(b),led:Codec.hex(l)}});CUR=0");await nav('Геймпад');await g.click('text="Перевести в DInput"');await g.wait_for_function("LOG.some(x=>x[0]=='read')&&!document.querySelector('.bar')");await nav('Кнопки');await g.wait_for_selector('h1:has-text("Кнопки")');assert await ev('LOG.some(x=>x[0]=="mode"&&x[1]=="d")')
        assert await g.inner_text('.slots .on span')=='Main'
        # кнопки
        await g.click('[data-b="18"]');sel=g.locator('.mapgrid .card:nth-child(2) select');assert await sel.nth(0).input_value()=='pad' and await sel.nth(1).input_value()=='15'
        await sel.nth(0).select_option('turbo');await sel.nth(1).select_option('4');await shot('map');assert 'настройки' in await g.inner_text('.bar')
        await g.click('[data-b="19"]');await sel.nth(0).select_option('macro');await g.click('text="Настроить макрос"');await g.click('text="Добавить нажатие"');await shot('macro')
        await g.click('text="Записать в геймпад"');await g.wait_for_selector('text=Записано и проверено');assert await g.locator('.bar').count()==0
        k=await ev("(()=>{const b=Codec.unhex(PAD[0].cfg);return[Codec.key(b,18),Codec.key(b,19),Codec.macros(b)]})()");assert k[0]=={'type':'turbo','to':4,'rate':10,'toggle':False} and k[1]['type']=='macro' and len(k[2][0]['steps'])==4 and k[2][0]['key']==19,k
        w=await ev("LOG.find(x=>x[0]=='write')[1]");assert w['was']['cfg']!=w['cfg'] and w['led']==w['was']['led']
        await g.click('text="Удалить макрос"');assert (await ev("Codec.key(Codec.unhex(PAD[0].cfg),19)"))['type']=='macro';await g.click('text="Отменить правки"')
        # остальные страницы
        for t,n in [('Стики','stick'),('Курки в профиле','trig'),('Вибрация','vib'),('Гироскоп','gyro'),('Подсветка','light'),('Профили и копии','lib'),('Геймпад','dev'),('Проверка','test'),('Программа','app'),('Клавиатура и мышь','soft'),('Адаптивные триггеры','adapt')]:
            await nav(t);await g.wait_for_selector(f'h1:has-text("{t}")');await g.wait_for_timeout(120);await shot(n)
            assert not er,(t,er)
            for wd in (760,1180):
                await g.set_viewport_size({'width':wd,'height':1500});assert await ev("document.querySelector('main').scrollWidth<=document.querySelector('main').clientWidth"),(t,wd)
            assert await ev("document.querySelector('.bar')===null"),t
        # адаптивные: ограничения профиля, смесь, сильный удар
        await g.click('text="Открыть полный диапазон в профиле"');await g.wait_for_timeout(300);m=await ev("Codec.motor(Codec.unhex(PAD[0].cfg))");assert m=={'on':True,'min':[0,0],'max':[255,255],'scale':100},m;assert await g.locator('text="Открыть полный диапазон в профиле"').count()==0
        L=g.locator('section.L').first;await L.locator('text="Гонка"').first.click();await L.locator('text="Переключать курок на другой эффект"').click();await g.wait_for_timeout(200);c=await ev('SETS.at(-1).mix[0]');assert c['quiet']=={'mode':1,'p':[0,30,0,0,0]} and c['strong']['mode']==4 and c['strongAt']==220 and c['keep'],c;await shot('mix')
        await g.click('#on');await g.wait_for_timeout(200);assert await ev('SETS.at(-1).on')==False;await g.click('#on')
        # клавиатура
        await nav('Клавиатура и мышь');await g.click('[data-b="20"]');await g.select_option('select[aria-label="Действие"]','1');await g.click('[data-k="cap"]');await g.keyboard.press('Control+KeyE');await g.wait_for_timeout(200);c=await ev('SETS.at(-1).soft.keys[18]');assert c=={'kind':1,'code':69,'mods':1},c
        await g.click('[data-k="cap"]');await g.keyboard.press('Shift');await g.wait_for_timeout(200);assert await ev('SETS.at(-1).soft.keys[18]')=={'kind':1,'code':0,'mods':2};await g.select_option('select[aria-label="Гироскоп"]','2');await g.wait_for_timeout(150);await shot('soft2')
        # профиль, ошибка записи, повторное подключение
        await g.click('.slots button:nth-child(4)');await g.wait_for_function("document.querySelector('.slots .on span')?.textContent==='DS2'");assert await ev('CUR')==3
        await nav('Вибрация');await g.click('text="Как с завода"');await ev('FAIL=1');await g.click('text="Записать в геймпад"');await g.wait_for_selector('text=Геймпад не начал запись.');assert await g.locator('.bar').count()==1;await ev('FAIL=0;plug()');await g.wait_for_selector('text=Незаписанные правки на месте');await g.click('text="Записать в геймпад"');await g.wait_for_function("!document.querySelector('.bar')")
        await nav('Профили и копии');await g.wait_for_selector('.item');await g.locator('.item >> text="Открыть"').last.click();await g.wait_for_selector('.bar');await g.click('text="Отменить правки"')
        await nav('Подсветка');await g.click('text="Ровный свет"');await g.click('summary');await ev("(()=>{const i=document.querySelectorAll('details input')[2];i.value='#336699';i.dispatchEvent(new Event('change'))})()");await g.click('text="Записать в геймпад"');await g.wait_for_function("!document.querySelector('.bar')");assert (await ev("Codec.light(Codec.unhex(PAD[3].led)).lamps"))[2]=='#336699'
        await nav('Программа');await g.click('text="Отключить службу, оставить драйвер"');await g.wait_for_selector('text=Служба Flydigi: отключена');await g.wait_for_timeout(200);await shot('fly');await g.click('text="Вернуть службу"');await g.wait_for_selector('text=Служба Flydigi: работает')
        await ev("CUR=1");await g.wait_for_timeout(300)
        # датчики
        await nav('Проверка');await ev("ST={...ST,raw:{Buttons:0,LT:0,RT:0,LX:0,LY:0,RX:0,RY:0},gyro:[0,-120,3],accel:[0,1,0]}");await g.wait_for_timeout(300);assert await g.inner_text('#o_g1')=='120' and '1.00' in await g.inner_text('#acc')
        assert not await g.is_visible('#asleep');await ev("ST={...ST,asleep:true}");await g.wait_for_selector('#asleep');await g.click('text="Включить датчики"');await g.wait_for_timeout(500);assert (await ev('SETS.at(-1)'))['sense']==3 and await g.locator('text="Включать датчики командой"').count()==1;await shot('sens');await ev("ST={...ST,asleep:false}")
        # режим DualSense
        await nav('Адаптивные триггеры');await g.click('text="DualSense: эффекты из игры"');await g.wait_for_timeout(400);assert (await ev('SETS.at(-1)'))['kind']==1 and await g.locator('text="Без вибрации"').count()==0
        await g.click('text="Сопротивление"');f=(await ev('LOG.filter(x=>x[0]=="tryds").at(-1)'))[1];assert f[:3]==[0x21,0xfc,3] and f[3:7]==list(((4*sum(1<<3*z for z in range(2,10)))).to_bytes(4,'little')),f
        await ev("ST={...ST,ds:false,virt:false,virtErr:'Не найден драйвер виртуального DualSense'}");await g.click('text="Установить драйвер"');await g.wait_for_selector('text=виртуальный DualSense подключён');await g.wait_for_selector('text=Виртуальный DualSense подключён');await g.wait_for_timeout(300);assert await g.locator('text="Установить драйвер"').count()==0
        await g.click('text="Щелчки"');assert (await ev('LOG.at(-1)'))==['feel',1]
        await g.click('text="По высоте звука"');await g.wait_for_timeout(300);assert (await ev('SETS.at(-1)'))['hapSplit'] is True
        await g.click('text="Игра управляет подсветкой геймпада"');await g.click('dialog >> text="Нет"');await g.wait_for_selector('text=горят синим');await g.click('dialog >> text="Да"');await g.wait_for_selector('text=Подсветкой управляет игра');await g.wait_for_timeout(400);assert (await ev('SETS.at(-1)'))['glow']==3 and (await ev("LOG.filter(x=>x[0]=='light').map(x=>x[1].slot)"))==[1,3,0]
        await g.click('text="Настроить мигание"');await g.wait_for_selector('text=Быстрое мигание')
        for wait in (60,250):
            for _ in range(6): await g.click('text="Красный!"');await g.wait_for_timeout(wait)
            if wait==60: await g.wait_for_selector('text=Медленное мигание')
        await g.wait_for_selector('text=Мигание настроено');await g.wait_for_timeout(300);c=await ev('SETS.at(-1)');assert c['loop3']>c['loop1']*1.3>50,c;assert (await ev("LOG.filter(x=>x[0]=='blink').map(x=>x[1].slot)"))==[1,3,0]
        G='input[aria-label="Пауза между сменами цвета"]';await g.fill(G,'-3');await g.press(G,'Tab');await g.wait_for_timeout(300);assert (await ev('SETS.at(-1)'))['lightGap']==0 and await g.input_value(G)=='0'
        await g.fill(G,'20');await g.press(G,'Tab');await g.wait_for_timeout(300);assert (await ev('SETS.at(-1)'))['lightGap']==20
        await g.click('.lang button:has-text("EN")');await g.wait_for_selector('text=Adaptive triggers');await g.wait_for_timeout(300);assert (await ev('SETS.at(-1)'))['lang']=='en'
        left=await ev("[...document.querySelectorAll('main,aside')].map(e=>e.innerText).join('\\n')");import re as _re;ru=sorted(set(_re.findall('[А-Яа-яЁё][А-Яа-яЁё ,.:«»—-]*',left)))
        print('непереведено:',ru[:40]);await shot('en')
        assert 'Warning: changing the colour' in left,left[:300]
        await g.click('.lang button:has-text("RU")');await g.wait_for_selector('text=Адаптивные триггеры');await g.wait_for_timeout(300);assert (await ev('SETS.at(-1)'))['lang']=='ru'
        T='select[aria-label="Нажатие тачпада"]';await ev('NOKEY=1');await g.select_option(T,'6');await g.wait_for_selector('text=Геймпад не сообщил о нажатии');assert await g.input_value(T)=='0'
        await ev('NOKEY=0');await g.select_option(T,'6');await g.wait_for_selector('text=Кружок теперь нажимает тачпад');await g.wait_for_timeout(300);assert (await ev('SETS.at(-1)'))['dsTouch']==0x801 and await g.input_value(T)=='6'
        await ev("ST={...ST,color:'#ff8800'}");await g.wait_for_timeout(250);assert await ev("document.querySelector('#gcol').style.background")=='rgb(255, 136, 0)'
        await ev("ST={...ST,noUSB:'Не найден драйвер usbip-win2'}");await g.wait_for_selector('text=Install-Drivers');await ev("ST={...ST,noUSB:'',sound:true,soundOn:true,hl:60,hr:30}");await g.wait_for_selector('text=и шлют звуковую вибрацию');assert await g.inner_text('#o_hl')=='60'
        await g.wait_for_timeout(7000);await shot('ds')
        for wd in (760,1180):
            await g.set_viewport_size({'width':wd,'height':1500});assert await ev("document.querySelector('main').scrollWidth<=document.querySelector('main').clientWidth"),wd
        await g.click('text="Xbox: эффекты по вибрации"');await g.wait_for_selector('text="Без вибрации"')
        assert not er,er;print('окно ok');await b.close()
asyncio.run(main())
