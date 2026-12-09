# صوتي — ملصقات صوتية للواتساب

## كيف بيشتغل
1. الموقع (`index.html`) بيسجّل الصوت ويقصّه ويحط المؤثر. وفيه محرر للملصق: صورة بتتحرك وبتكبر وبتدور، إطار بطاقة أو دائرة أو بلا خلفية (شفاف)، كلام بحجم ولون ومكان من اختيارك، وحركة مع الصوت.
2. الموقع بيرسم الملصق إطار إطار (10 بالثانية، شفاف) وبيبعت الإطارات مع الصوت للبوت (`bot/`).
3. البوت بيجمعهم بـ ffmpeg لـ **WebP متحرك شفاف (أقل من 1MB) + صوت Ogg/Opus**، وبيبعته للغروب كـ **ملصق صوتي** (`StickerMessage` ومعه `audioMessage`).
4. المستخدم بيحفظ الملصق من الغروب (إضافة للمفضلة) وبيضل الصوت معه.

ليش بوت؟ لأن الصوت مش جوّا ملف الملصق، هو مرفق بنفس الرسالة. عشان هيك الاستيراد من المعرض بيطلّع الملصق بلا صوت.

## التشغيل
### البوت على Railway (الأسهل)
1. railway.com ← New Project ← Deploy from GitHub repo ← `sawti-sound-sticker`.
2. Settings ← **Root Directory** = `bot`.
3. Variables:
   - `ADMIN_KEY` = كلمة سر طويلة من عندك
   - `ALLOW_ORIGIN` = `https://0ahmad0.github.io`
   - `TRUST_PROXY` = `1`
4. اعمل **Volume** واربطه على `/data`، مشان جلسة الواتساب ما تروح مع كل تحديث.
5. Settings ← Networking ← **Generate Domain**.
6. افتح `https://الدومين/setup?key=ADMIN_KEY` وامسح الـ QR من واتساب **رقم البوت** (الأجهزة المرتبطة ← ربط جهاز).
7. بعد الربط نفس الصفحة بتعرضلك غروبات البوت. انسخ الـ JID وحطه بمتغير `GROUP_JID`.

### البوت مجاناً على موبايل أندرويد قديم (Termux)
1. نزّل **Termux** من F-Droid (نسخة Google Play قديمة).
2. بـ Termux:

       pkg install -y golang ffmpeg git cloudflared
       git clone https://github.com/0Ahmad0/sawti-sound-sticker && cd sawti-sound-sticker/bot
       go build -o bot .
       termux-wake-lock
       ADMIN_KEY=كلمة-سر ALLOW_ORIGIN=https://0ahmad0.github.io ./bot

3. بجلسة Termux تانية (اسحب من اليسار ← New session):

       cloudflared tunnel --url http://localhost:8080

   بيعطيك رابط `https://xxxx.trycloudflare.com`. هاد هو `BOT_URL`، وصفحة الربط بتصير `رابط/setup?key=...`.
4. خلي الموبايل عالشاحن وعالواي فاي، وطفّي «تحسين البطارية» لـ Termux.

الرابط المؤقت بيتغير كل ما تعيد تشغيل cloudflared. لرابط ثابت متل `bot.ahmadalhariri.dev`، اعمل Named Tunnel إذا كان الدومين على Cloudflare.

### البوت على VPS
    cd bot && docker build -t sawti-bot .
    docker run -d --restart=always -p 8080:8080 -v sawti-data:/data -e ADMIN_KEY=... -e ALLOW_ORIGIN=https://0ahmad0.github.io sawti-bot

وبعدين نفس الخطوة 6 و7 عن طريق `http://IP:8080/setup?key=...`. وبتقدر كمان تشوف الـ QR بـ `docker logs`.

| المتغير | معناه |
|---|---|
| `ADMIN_KEY` | كلمة سر صفحة `/setup` (بدونها الصفحة مقفولة) |
| `GROUP_JID` | الغروب اللي بينزل فيه الملصق |
| `ALLOW_ORIGIN` | دومين موقعك (CORS) |
| `PORT` | الافتراضي 8080 |
| `TRUST_PROXY` | `1` إذا كان ورا بروكسي |

### الموقع
بأول السكربت بـ `index.html` عبّي:

    const BOT_URL='https://bot.yourdomain.com', GROUP_LINK='https://chat.whatsapp.com/XXXX';

وارفع المجلد على Vercel أو Netlify (بدون مجلد `bot`).

## تنبيهات
- whatsmeow مكتبة **غير رسمية**. استعمل رقم مخصص للبوت، لأن الرقم ممكن ينحظر.
- أي حدا بيقدر يبعت للغروب من الموقع، فخلي الغروب «المشرفين بس بيكتبوا» وخلي البوت مشرف. وفي حد مدمج: ملصق وحد كل 20 ثانية لكل IP.
- غروب الواتساب حده 1024 عضو. لما يمتلي اعمل غروب تاني وغيّر `GROUP_JID` و`GROUP_LINK`.
