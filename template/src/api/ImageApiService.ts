import { ApiService } from "./ApiService";

export default class ImageApiService extends ApiService {
    constructor(token: string) {
        super("images");

        this.api = this.api.extend({
            headers: {
                Authorization: token,
            },
        });
    }

    // @ts-expect-error idc
    // eslint-disable-next-line @typescript-eslint/no-unused-vars
    async post(file: File): Promise<void> {}

    // @ts-expect-error idc
    // eslint-disable-next-line @typescript-eslint/no-unused-vars
    async delete(id: string, filename: string): Promise<void> {}
}
