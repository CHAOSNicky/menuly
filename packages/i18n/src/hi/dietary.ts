import type { dietary as english } from "../en/dietary";

export const dietary: Record<keyof typeof english, string> = {
  "dietary.veg": "शाकाहारी",
  "dietary.non_veg": "मांसाहारी",
  "dietary.egg": "अंडा है",
  "dietary.tick": "मैंने आहार और एलर्जी का विवरण जाँच लिया है और वह सही है",
  "dietary.unconfirmed":
    "ये आहार और एलर्जी के विवरण Menuly ने भरे हैं। पुष्टि होने तक ग्राहकों को “जानकारी नहीं दी गई” दिखेगा।",
};
