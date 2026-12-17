import { ApiService } from "./ApiService";

export default class UserApiService extends ApiService {
    constructor(token: string) {
        super("users");

        this.api = this.api.extend({
            headers: {
                Authorization: token,
            },
        });
    }
}
