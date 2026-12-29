# The trial at home

Try ordering at tables with a laptop and two phones, all on the same home Wi-Fi. It runs a test restaurant on the laptop. Nothing is deployed, and nothing is kept after you stop it.

## Once

1. Install [Docker Desktop](https://www.docker.com/products/docker-desktop/) and start it.
2. On the branch's GitHub page, press **Code**, then **Download ZIP**, and unzip it.

## Start

1. Find the laptop's Wi-Fi address: on Windows run `ipconfig`, on a Mac run `ipconfig getifaddr en0`. It looks like `192.168.1.10`.
2. Open a terminal in the unzipped folder and run one of these, with your address.

Mac:

```bash
TRIAL_IP=192.168.1.10 docker compose -f dev/trial/compose.yaml up --build
```

Windows (PowerShell):

```powershell
$env:TRIAL_IP="192.168.1.10"; docker compose -f dev/trial/compose.yaml up --build
```

The first start takes a few minutes. When it says **Menuly is ready**, it shows the address to open and the two logins. If Windows asks about the firewall, allow private networks.

Browsers warn that the certificate is not trusted, because the laptop made it itself. On the laptop press **Advanced**, then **Proceed**. On a phone press **Advanced** or **Show details**, then visit the website. A phone may warn twice, once for each address. This is expected here only.

## Try

1. **Laptop:** log in with the Owner login, open **Tables and QR codes**, add tables 1 to 2, tick **Take orders from tables**, save, and download the QR code of Table 1. Open the picture on screen.
2. **Laptop:** open **Live orders** and press **Turn sound on**.
3. **Phone 1:** scan the QR code with the camera, add a dish and send it. The phone shows a 4-digit number.
4. **Laptop:** press **Enter PIN**, type the number. The order goes to the kitchen.
5. **Phone 2:** scan the same code and send an order. Phone 1 is asked whether to allow it: answer yes, and try no on another try.
6. **Phone 1:** call the waiter. On the laptop press **On my way**.
7. **Laptop:** close the table, then scan again with a phone. It must see nothing of the last visit.
8. **Laptop:** on **Tables and QR codes**, choose the **Kitchen language** and save. Open **Kitchen** in a second window and press the sound button.
9. **Phone 1:** order again. **Laptop:** press **Enter PIN** and type the number. The dish appears on the kitchen screen. Press **Start**, then **Ready** (in the chosen language); **Live orders** then says **Ready to serve**.

To try as Staff, log out and log in with the Staff login.

## Stop

Press Ctrl+C in the terminal, then:

```bash
docker compose -f dev/trial/compose.yaml down
```

## If a phone cannot open the page

- The phone must be on the same Wi-Fi, not on mobile data. Guest networks often block this.
- Some routers refuse addresses of this kind. Set the phone's DNS to `1.1.1.1`, or try another Wi-Fi or a hotspot from the second phone.
- If the laptop's address changed, stop and start again with the new one, and download the QR code again.

The logins are public test logins, so run this only on your own Wi-Fi and stop it afterwards. The address contains the laptop's home-network number and is looked up through the public service sslip.io.
